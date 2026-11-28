# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: sms-events.contract.spec.js >> panel.sse.open.connected, panel.sse.sms, panel.sse.resync
- Location: e2e/sms-events.contract.spec.js:19:1

# Error details

```
Test timeout of 45000ms exceeded.
```

# Page snapshot

```yaml
- generic [ref=e4]:
  - generic [ref=e5]:
    - complementary [ref=e6]:
      - button "SMS Gateway SMS Gateway sse@example.test" [ref=e8] [cursor=pointer]:
        - generic [ref=e9]:
          - img "SMS Gateway" [ref=e10]
          - generic [ref=e21]:
            - generic [ref=e22]: SMS Gateway
            - generic [ref=e23]: sse@example.test
      - navigation [ref=e27]:
        - button "dashboard" [ref=e28] [cursor=pointer]:
          - generic [aria-hidden] [ref=e30]: ⌘GD
        - button "сообщения" [ref=e38] [cursor=pointer]:
          - generic [aria-hidden] [ref=e41]: ⌘GS
        - button "устройства" [ref=e46] [cursor=pointer]:
          - generic [aria-hidden] [ref=e48]: ⌘GU
        - button "api ключи" [ref=e53] [cursor=pointer]:
          - generic [aria-hidden] [ref=e55]: ⌘GK
        - button "вебхуки" [ref=e61] [cursor=pointer]:
          - generic [aria-hidden] [ref=e63]: ⌘GV
      - generic [ref=e71]: by PavelShe11
    - separator "Ширина левой панели" [ref=e72]
  - generic [ref=e73]:
    - generic [ref=e74]:
      - generic [ref=e76]:
        - generic [ref=e77]: сообщения
        - generic [ref=e78]: SMS
      - main [ref=e79]:
        - generic [ref=e81]:
          - generic [ref=e82]:
            - generic [ref=e83]: Отправить сообщение
            - generic [ref=e84]:
              - textbox "+7 921 555 0142" [ref=e89]
              - generic [ref=e90]:
                - textbox "Текст сообщения..." [ref=e91]
                - generic [ref=e92]: 0/300
              - button "Авто" [disabled] [ref=e95]
              - button "Авто" [ref=e101] [cursor=pointer]
              - button "Отправить" [disabled] [ref=e106]
            - generic [ref=e110]: Нет онлайн-устройств — подключите устройство, чтобы отправить.
          - generic [ref=e115]:
            - generic [ref=e116]:
              - textbox "Поиск по номеру или тексту..." [ref=e122]
              - button "Все направления" [ref=e124] [cursor=pointer]
              - button "Все устройства" [ref=e130] [cursor=pointer]
              - button "Обновить" [ref=e135] [cursor=pointer]:
                - text: Обновить
                - generic [aria-hidden] [ref=e139]: ⌘R
            - generic [ref=e140]:
              - button "Все 1" [ref=e141] [cursor=pointer]:
                - text: Все
                - generic [ref=e142]: "1"
              - button "В ожидании 0" [ref=e143] [cursor=pointer]:
                - text: В ожидании
                - generic [ref=e144]: "0"
              - button "На устройстве 0" [ref=e145] [cursor=pointer]:
                - text: На устройстве
                - generic [ref=e146]: "0"
              - button "Отправлено 0" [ref=e147] [cursor=pointer]:
                - text: Отправлено
                - generic [ref=e148]: "0"
              - button "Доставлено 0" [ref=e149] [cursor=pointer]:
                - text: Доставлено
                - generic [ref=e150]: "0"
              - button "Получено 0" [ref=e151] [cursor=pointer]:
                - text: Получено
                - generic [ref=e152]: "0"
              - button "Ошибки 0" [ref=e153] [cursor=pointer]:
                - text: Ошибки
                - generic [ref=e154]: "0"
              - generic [ref=e155]:
                - generic [aria-hidden] [ref=e156]: ⌘;
                - generic [aria-hidden] [ref=e157]: ⌘'
            - table [ref=e159]:
              - rowgroup [ref=e160]:
                - row [ref=e161]:
                  - columnheader [ref=e162]:
                    - generic [ref=e163] [cursor=pointer]
                  - columnheader "ВРЕМЯ СТАТУСА" [ref=e164]
                  - columnheader "НАПР." [ref=e165]
                  - columnheader "СТАТУС" [ref=e166]
                  - columnheader "ТЕЛЕФОН" [ref=e167]
                  - columnheader "ТЕКСТ" [ref=e168]
                  - columnheader "УСТРОЙСТВО" [ref=e169]
                  - columnheader "SIM" [ref=e170]
                  - columnheader [ref=e171]
              - rowgroup [ref=e172]:
                - row [ref=e173] [cursor=pointer]:
                  - cell [ref=e174]
                  - cell "21:07:04" [ref=e176]
                  - cell [ref=e177]
                  - cell "Отменено" [ref=e181]
                  - cell "+12025550123" [ref=e188]
                  - cell "contract-a257c74b-c505-4c1f-afcf-2d3a2b71a858" [ref=e189]
                  - cell [ref=e190]
                  - cell "—" [ref=e191]
                  - cell [ref=e193]:
                    - generic [ref=e194]:
                      - button "Копировать" [ref=e195]
                      - button "Удалить" [ref=e200]
            - generic [ref=e204]:
              - generic [ref=e206]:
                - generic [aria-hidden] [ref=e207]: ⌘←
                - button "Предыдущая (⌘←)" [disabled] [ref=e208]
                - button "Страница 1" [ref=e212] [cursor=pointer]: "1"
                - button "Следующая (⌘→)" [disabled] [ref=e213]
                - generic [aria-hidden] [ref=e217]: ⌘→
              - generic [ref=e218]: 1–1 из 1
    - generic [ref=e219]:
      - generic [ref=e220]: 0/0 online
      - generic [ref=e222]: ·
      - generic [ref=e223]: 0 in queue
      - generic [ref=e224]: v1.0.0
```