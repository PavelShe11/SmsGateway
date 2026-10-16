package service

import (
	"context"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// assignment — принятое решение, которое осталось только доставить (стадия 3, §7).
type assignment struct {
	deviceID uuid.UUID
	sms      *entity.Sms
}

// DispatchService — стадии 1 и 2 (§7): проход распределения по аккаунту и раздача заявок
// на доставку. Отдельно от SmsService: триггеры только ставят задачу, а проход исполняет
// воркер задач — общих зависимостей у них нет.
type DispatchService struct {
	tx         Transactor
	store      DispatchStore
	locator    DeviceLocator
	signals    SignalPublisher
	deliveries DeliveryScheduler
	log        *zap.Logger
}

func NewDispatchService(tx Transactor, store DispatchStore, locator DeviceLocator, signals SignalPublisher, deliveries DeliveryScheduler, log *zap.Logger) *DispatchService {
	return &DispatchService{tx: tx, store: store, locator: locator, signals: signals, deliveries: deliveries, log: log.Named("dispatch-service")}
}

// RunPass — один проход распределения по всему парку аккаунта (стадия 1, §7) и раздача
// заявок на доставку. Вызывает воркер задач; ошибка означает, что проход не состоялся и
// его нужно повторить. Неудача доставки ошибкой прохода не является: выдача уже
// зафиксирована, а недоставленное пересмотрит следующий проход (§6).
func (s *DispatchService) RunPass(ctx context.Context, userID uuid.UUID) error {
	assignments, err := s.runPass(ctx, userID)
	if err != nil {
		return err
	}
	// Вне лока намеренно: под ним разрешены только выборка, подсчёт мест и фиксация (§7).
	s.deliver(ctx, assignments)
	return nil
}

func (s *DispatchService) runPass(ctx context.Context, userID uuid.UUID) ([]assignment, error) {
	var out []assignment
	st := s.store
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		// Лок — первой строкой транзакции: всё, что делается до него, делается вне защиты.
		// Под локом — только выборка, подсчёт мест и фиксация выдачи, без сетевых вызовов (§7).
		if err := st.LockUser(ctx, userID); err != nil {
			return fmt.Errorf("lock user dispatch: %w", err)
		}
		candidates, err := st.Candidates(ctx, userID)
		if err != nil || len(candidates) == 0 {
			return err
		}

		// Бюджет выборки — ВСЕ места парка, а не только свободные. В очередь по FIFO
		// попадают и SMS, уже выданные кандидату с пустым handed_at (§6): своё место такая
		// строка держит, нового ей не нужно — возврат и захват в проходе сходятся в ноль.
		// Считать бюджет в свободных местах значит списывать с неё плату за место, которое
		// она и так занимает, и тогда досылка идёт не пачкой, а порциями по «ёмкость минус
		// занято» — со скоростью освобождения мест. Потолок остаётся честным: больше одной
		// SMS на место парк не примет, а настоящий гейт ёмкости стоит дальше — eligibleFor
		// и ClaimSmsForDevice (§2, §8). Ёмкость положительна всегда (CHECK, §2), поэтому
		// при непустом списке кандидатов бюджет ненулевой и отдельного выхода не требует.
		var budget int32
		for _, d := range candidates {
			budget += d.QueueCapacity
		}

		queue, err := st.PendingQueue(ctx, userID, budget)
		if err != nil || len(queue) == 0 {
			return err
		}

		strategy, err := st.Strategy(ctx, userID)
		if err != nil {
			return err
		}
		// Единственное место, где имя стратегии вообще используется. Дальше проход не
		// знает ни какая она, ни есть ли у неё состояние: у random и least_loaded save —
		// это noSave, и отдельной проверки здесь не нужно.
		b, save, err := balancer.Load(ctx, strategy, st, userID)
		if err != nil {
			return err
		}

		out = s.assign(ctx, st, b, candidates, queue)
		if len(out) == 0 {
			// SMS не взял никто — ходов не было, состояние двигать не за что (§4).
			return nil
		}
		return save(ctx)
	})
	return out, err
}

// assign — этап 5 стадии 1 (§7). Внешний цикл по SMS, а не по кандидатам: если внешним
// сделать цикл по телефонам и набирать каждому пачку целиком, первый по стратегии
// телефон забился бы доверху, и до второго очередь дошла бы только после него — вместо
// обещанных §3 «А, Б, В, А, Б» получится «А, А, А, А». Цикл по SMS даёт заодно FIFO по
// всему аккаунту вместо FIFO отдельно внутри каждого телефона.
func (s *DispatchService) assign(
	ctx context.Context,
	st DispatchStore,
	b balancer.Balancer,
	candidates []*entity.Device,
	queue []*PendingSms,
) []assignment {
	var out []assignment
	for _, sms := range queue {
		eligible := eligibleFor(sms, candidates)

		// Адресованная SMS (устройство/SIM ещё наши) идёт в обход балансировщика целиком —
		// не только выбором, но и Record'ом: если бы он всё равно срабатывал, адресованный
		// трафик двигал бы ротацию/веса, посчитанные только для ничьих SMS (§4), и
		// следующая ничья SMS того же прохода уехала бы не тому. Как только адресат
		// потерян, addressed гаснет вместе с ограничением в eligibleFor, и SMS становится
		// обычной ничьей — её раскладывает стратегия.
		//
		// Получатель ищется ПО ЛИЧНОСТИ, а не по позиции в срезе. eligibleFor и так
		// оставляет адресованной SMS максимум одного кандидата, и eligible[0] дал бы тот же
		// результат — но держал бы это допущение снаружи кода, который на нём стоит: любое
		// послабление предиката молча превратило бы «её телефон» в «первый попавшийся».
		// Поиск по id не зависит от предиката вовсе — не тот телефон он вернуть не может.
		var picked *entity.Device
		if addressed(sms) {
			// nil означает «этого телефона среди кандидатов нет»: офлайн, неактивен, забит
			// или SIM сейчас вообще ни в одном нашем устройстве. Никто не берёт — SMS ждёт
			// свой телефон, а не уезжает к соседнему.
			picked = candidateByID(eligible, addressee(sms))
		} else {
			picked = b.Pick(eligible)
		}
		if picked == nil {
			// ponytail: временная диагностика «прогрессии» — почему SMS не разместилась.
			logger.Ctx(ctx, s.log).Debug("sms not placed",
				zap.String("sms_id", sms.ID.String()),
				zap.Bool("addressed", addressed(sms)),
				zap.Int("eligible", len(eligible)),
				zap.Int("candidates", len(candidates)))
			continue // разместить некуда — SMS остаётся в очереди до следующего триггера
		}

		claimed, err := st.Claim(ctx, sms.ID, picked.ID)
		if err != nil {
			logger.Ctx(ctx, s.log).Error("claim sms failed", zap.String("sms_id", sms.ID.String()), zap.Error(err))
			continue
		}
		if !claimed {
			// Проигранная попытка тихо уступает: под локом это означать нечего (§8).
			logger.Ctx(ctx, s.log).Debug("claim rejected", zap.String("sms_id", sms.ID.String()))
			continue
		}

		// Пересчёт мест двусторонний (§7): у получателя стало на одно меньше, а у
		// прежнего — на одно больше, если SMS отобрали по ветке пересмотра брони. Без
		// второй половины телефон А до конца прохода числится занятым SMS, которая уже
		// уехала к Б: проход недодаст, а порядок least_loaded перекосится. Порядок
		// «сначала вернуть, потом занять» важен: если получатель тот же, +1 и −1 сходятся.
		releaseSlot(candidates, sms.AssignedDeviceID)
		takeSlot(candidates, picked.ID)

		if !addressed(sms) {
			b.Record(picked)
		}
		sms.AssignedDeviceID = &picked.ID
		out = append(out, assignment{deviceID: picked.ID, sms: sms.Sms})
	}
	return out
}

// addressed — тот же критерий, что различает ветки eligibleFor (§6): SMS адресована
// конкретному устройству/SIM, и адресат ещё наш. Вынесен отдельно, потому что assign
// должен знать об адресации ДО выбора — чтобы не подпускать балансировщик к такой SMS
// вовсе, а не просто не сохранять его решение.
func addressed(sms *PendingSms) bool {
	return (sms.RequestedSimID != nil && !sms.SimLost) ||
		(sms.RequestedDeviceID != nil && !sms.DeviceLost)
}

// addressee — телефон, за которым закреплена SMS, или nil, если закреплять не за кем.
// Порядок веток тот же, что и у ограничений eligibleFor: пока адресат наш, получатель —
// он, где бы ни стояла SIM; отпал по отвязке — держит SIM, и получатель тот, в ком она
// стоит сейчас (§19). nil возвращается и когда SIM не стоит ни в одном устройстве: SMS
// адресована, ждать её есть кому, но прямо сейчас отдавать некому.
//
// Обе половины — «куда», а не «можно ли»: право на выдачу проверяет eligibleFor, и искать
// результат addressee нужно именно среди её кандидатов, иначе мимо пройдёт гейт ёмкости.
func addressee(sms *PendingSms) *uuid.UUID {
	if sms.RequestedDeviceID != nil && !sms.DeviceLost {
		return sms.RequestedDeviceID
	}
	if sms.RequestedSimID != nil && !sms.SimLost {
		return sms.SimDeviceID
	}
	return nil
}

// eligibleFor — «кому эта SMS может достаться» (§6, этап 5). Предикат живёт в коде
// прохода, а не в SQL: раз внешний цикл идёт по SMS, одна выборка на проход дешевле
// запроса на каждого кандидата (§7). Фильтр is_online AND is_active здесь не
// повторяется — кандидаты собраны с ним на этапе 2, и в списке по определению только они.
func eligibleFor(sms *PendingSms, candidates []*entity.Device) []*entity.Device {
	out := make([]*entity.Device, 0, len(candidates))
	for _, d := range candidates {
		// Гейт (§2) стоит здесь, а не в стратегии: на вход ей идут только те, у кого
		// место есть. Отдай счёт мест стратегиям — и при random или round_robin ёмкость
		// не сработала бы вообще (§4).
		//
		// Своё же место SMS у себя не отнимает: пересматриваемая по ветке handed_at IS NULL
		// (§6) уже занимает слот своего прежнего получателя, и для НЕГО этот слот считать
		// занятым нельзя — иначе телефон ровно на ёмкости не смог бы перезабрать
		// собственную задачу и та ждала бы чужого sent. Ровно то же исключение, что
		// o.id <> s.id в гейте ClaimSmsForDevice (§8) — предикат подбора обязан совпадать
		// с условием фиксации.
		free := freeSlots(d)
		if sms.AssignedDeviceID != nil && *sms.AssignedDeviceID == d.ID {
			free++
		}
		if free <= 0 {
			continue
		}
		// Устройство и SIM — два независимых ограничения, а не ветки одного выбора: ровно
		// так их складывает условие фиксации (ClaimSmsForDevice, §8), и предикат подбора
		// обязан с ним совпадать. Приоритет SIM над устройством расходился с SQL ровно на
		// случае «указаны оба, SIM переехала»: проход выбирал новый телефон SIM, а UPDATE
		// отказывал — SMS молча пропускалась каждым проходом.
		//
		// Ограничение перестаёт действовать, только когда становится неисполнимым, — то
		// есть при отвязке (DeviceLost/SimLost, §19). Пока телефон наш, выбор пользователя
		// держит SMS за ним: не онлайн — значит ждём, а не едем к другому.
		if sms.RequestedDeviceID != nil && !sms.DeviceLost && *sms.RequestedDeviceID != d.ID {
			continue
		}
		// Телефон, в котором эта SIM стоит СЕЙЧАС, а не тот, кому адресовали: она могла
		// переехать между проходами, и на этом держится hold (§19). Переезд меняет
		// получателя только у SMS, за которой не закреплено ещё и устройство.
		if sms.RequestedSimID != nil && !sms.SimLost &&
			(sms.SimDeviceID == nil || *sms.SimDeviceID != d.ID) {
			continue
		}
		// Ничья (или адресат/SIM больше не наши, §19) — подходит любой кандидат.
		out = append(out, d)
	}
	return out
}

// freeSlots — та же метрика, что у гейта §2: Queue считает выданное и не отчитанное
// sent/send_error. Проход двигает Queue по ходу раскладки, поэтому значение свежее на
// каждую SMS без повторного запроса.
func freeSlots(d *entity.Device) int32 { return d.QueueCapacity - d.Queue }

func takeSlot(candidates []*entity.Device, id uuid.UUID) {
	if d := candidateByID(candidates, &id); d != nil {
		d.Queue++
	}
}

// releaseSlot — прежнего получателя может не быть среди кандидатов вовсе: он офлайн,
// неактивен или уже не принадлежит аккаунту. Возвращать некуда — его счётчика в проходе
// нет, и его свободные места этот проход не интересуют (§7).
func releaseSlot(candidates []*entity.Device, id *uuid.UUID) {
	if d := candidateByID(candidates, id); d != nil {
		d.Queue--
	}
}

func candidateByID(candidates []*entity.Device, id *uuid.UUID) *entity.Device {
	if id == nil {
		return nil
	}
	for i := range candidates {
		if candidates[i].ID == *id {
			return candidates[i]
		}
	}
	return nil
}

// deliver — стадия 2 (§7): сообщает, что за устройством зафиксирована выдача. В сокет
// не пишет — запись с дедлайном в 10 секунд заняла бы воркера проходов, и несколько
// медленных телефонов остановили бы балансировку всего инстанса.
//
// Одна заявка или нотификация на устройство, а не на SMS: обе несут только device_id, и
// исполнитель заберёт весь хвост этого телефона одной выборкой (DeliverToDevice).
func (s *DispatchService) deliver(ctx context.Context, assignments []assignment) {
	seen := make(map[uuid.UUID]struct{}, len(assignments))
	for _, a := range assignments {
		if _, dup := seen[a.deviceID]; dup {
			continue
		}
		seen[a.deviceID] = struct{}{}

		if _, local := s.locator.Get(a.deviceID); local {
			s.deliveries.Trigger(ctx, a.deviceID)
			continue
		}
		if err := s.signals.Publish(ctx, SignalDispatch, a.deviceID); err != nil {
			logger.Ctx(ctx, s.log).Error("publish dispatch signal failed",
				zap.String("device_id", a.deviceID.String()), zap.Error(err))
		}
	}
}

// ScheduleDelivery — вход для сигнала dispatch: соседний инстанс зафиксировал выдачу за
// устройством и не нашёл его сокет у себя. «Моё ли это устройство» здесь не проверяется —
// это делает DeliveryService.DeliverToDevice, одним обращением к реестру сокетов.
func (s *DispatchService) ScheduleDelivery(ctx context.Context, deviceID uuid.UUID) {
	s.deliveries.Trigger(ctx, deviceID)
}
