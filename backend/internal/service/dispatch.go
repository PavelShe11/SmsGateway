package service

import (
	"context"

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

// DispatchForUser — один проход распределения по всему парку аккаунта (стадия 1, §7).
// Ошибку не возвращает: проход запускается из триггеров (§5), у которых нет никого, кому
// о неудаче можно было бы сообщить, — потерянный проход подберёт ближайший следующий
// триггер, чаще всего отчёт устройства о sent (§5, «Область прохода»).
func (s *SmsService) DispatchForUser(ctx context.Context, userID uuid.UUID) {
	assignments, err := s.runPass(ctx, userID)
	if err != nil {
		s.log.Error("dispatch pass failed", zap.String("user_id", userID.String()), zap.Error(err))
		return
	}
	// Доставка — вне лока намеренно: тормозящий сокет иначе остановил бы весь аккаунт (§7).
	s.deliver(ctx, assignments)
}

func (s *SmsService) runPass(ctx context.Context, userID uuid.UUID) ([]assignment, error) {
	var out []assignment
	err := s.dispatchTx.WithUserLock(ctx, userID, func(st DispatchStore) error {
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
func (s *SmsService) assign(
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
			s.log.Debug("sms not placed",
				zap.String("sms_id", sms.ID.String()),
				zap.Bool("addressed", addressed(sms)),
				zap.Int("eligible", len(eligible)),
				zap.Int("candidates", len(candidates)))
			continue // разместить некуда — SMS остаётся в очереди до следующего триггера
		}

		claimed, err := st.Claim(ctx, sms.ID, picked.ID)
		if err != nil {
			s.log.Error("claim sms failed", zap.String("sms_id", sms.ID.String()), zap.Error(err))
			continue
		}
		if !claimed {
			// Проигранная попытка тихо уступает: под локом это означать нечего (§8).
			s.log.Debug("claim rejected", zap.String("sms_id", sms.ID.String()))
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

// deliver — стадия 3 (§7) для тех устройств, чьи сокеты держит этот инстанс, и стадия 2
// для остальных. Идёт уже вне лока: под ним разрешены только выборка, подсчёт мест и
// фиксация, без сетевых вызовов.
func (s *SmsService) deliver(ctx context.Context, assignments []assignment) {
	remote := make(map[uuid.UUID]struct{})
	for _, a := range assignments {
		if _, local := s.locator.Get(a.deviceID); local {
			s.hand(ctx, a.deviceID, a.sms)
			continue
		}
		remote[a.deviceID] = struct{}{}
	}
	// Одна нотификация на устройство, а не на SMS: сигнал несёт только device_id, и
	// владелец всё равно заберёт весь хвост этого телефона одной выборкой.
	for deviceID := range remote {
		if err := s.signals.Publish(ctx, SignalDispatch, deviceID); err != nil {
			s.log.Error("publish dispatch signal failed",
				zap.String("device_id", deviceID.String()), zap.Error(err))
		}
	}
}

// DeliverToDevice — исполнение сигнала dispatch на инстансе-владельце. Выдача уже
// зафиксирована стадией 1, поэтому ни лока, ни повторного подбора здесь нет: только
// пометка и запись в сокет. Не владеет сокетом — молча выходит: сигнал широковещательный,
// и «это не про меня» — штатный исход для всех, кроме одного.
func (s *SmsService) DeliverToDevice(ctx context.Context, deviceID uuid.UUID) {
	if _, local := s.locator.Get(deviceID); !local {
		return
	}
	list, err := s.smsRepo.FindClaimedUnhandedForDevice(ctx, deviceID)
	if err != nil {
		s.log.Error("find claimed sms failed",
			zap.String("device_id", deviceID.String()), zap.Error(err))
		return
	}
	for _, sms := range list {
		s.hand(ctx, deviceID, sms)
	}
}

// hand — пометка ставится ДО записи в сокет и снимается, если запись не удалась (§7).
// Порядок «сначала пометка, потом запись» закрывает окно, в котором параллельный проход
// увидел бы handed_at IS NULL и отдал SMS другому телефону, — и смещает все сбои в
// безопасную сторону: падение между пометкой и записью даёт задержку (SMS ждёт телефон,
// который её не получал, до реконнекта), а не дубль.
func (s *SmsService) hand(ctx context.Context, deviceID uuid.UUID, sms *entity.Sms) {
	marked, err := s.smsRepo.MarkHanded(ctx, sms.ID, deviceID)
	if err != nil {
		s.log.Error("mark handed failed", zap.String("sms_id", sms.ID.String()), zap.Error(err))
		return
	}
	if !marked {
		// Пометку успел поставить кто-то другой — значит и в сокет пишет он.
		// Задвоения быть не может: сокет телефона существует в одном экземпляре (§7).
		return
	}

	if err := s.sender.SendSmsTask(deviceID, sms); err != nil {
		s.log.Warn("send task:send_sms failed, releasing handed_at",
			zap.String("sms_id", sms.ID.String()),
			zap.String("device_id", deviceID.String()),
			zap.Error(err))
		if err := s.smsRepo.UnmarkHanded(ctx, sms.ID, deviceID); err != nil {
			s.log.Error("unmark handed failed", zap.String("sms_id", sms.ID.String()), zap.Error(err))
		}
		return
	}
	s.log.Info("task:send_sms sent",
		zap.String("sms_id", sms.ID.String()), zap.String("device_id", deviceID.String()))
}

// DispatchForDevice — вход для триггеров, у которых устройство известно (3 и 5, §5).
// Сначала переотправка задач с проставленным handed_at, потом обычный проход по парку.
//
// Порядок — вопрос FIFO, а не корректности: старые задачи созданы раньше новых, логично
// отдать их первыми. На гейт он не влияет — непереотправленные задачи и так считаются
// занимающими места (§2), поэтому число свободных мест одинаково в любом порядке.
//
// Проход идёт по всему парку, а не по одному устройству: полный проход — надмножество
// узкого (см. «Сознательное отступление от §7» в шапке плана).
func (s *SmsService) DispatchForDevice(ctx context.Context, device *entity.Device) {
	if device.UserID == nil {
		return // отвязано: новых задач не даём, только дослать статус уже взятого (§19)
	}
	s.resendHanded(ctx, device.ID)
	s.DispatchForUser(ctx, *device.UserID)
}

// resendHanded — привязано только к триггеру 3 (WS-подключение): это единственный момент,
// когда телефон переходит из офлайна в онлайн. Выдача не переигрывается — assigned_device_id
// уже стоит, шлётся только task:send_sms (§8).
func (s *SmsService) resendHanded(ctx context.Context, deviceID uuid.UUID) {
	handed, err := s.smsRepo.FindHandedForDevice(ctx, deviceID)
	if err != nil {
		s.log.Error("find handed sms failed", zap.String("device_id", deviceID.String()), zap.Error(err))
		return
	}
	for _, sms := range handed {
		if err := s.sender.SendSmsTask(deviceID, sms); err != nil {
			// handed_at не снимаем: телефон, возможно, задачу уже получил в прошлый раз,
			// и вернуть её в общий подбор значило бы рискнуть дублем (§16).
			s.log.Warn("resend task:send_sms failed",
				zap.String("sms_id", sms.ID.String()), zap.Error(err))
			return // порядок FIFO важнее — на первой же неудаче останавливаемся
		}
	}
}
