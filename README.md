# Battlesnake

Бот на Go для Standard, Duels, Royale и Constrictor. Сервис принимает запросы Arena по HTTP. Бот оценивает возможные столкновения, количество доступных клеток, территорию, которую может занять раньше соперников, и путь к еде. В Royale учитывается урон от опасных клеток, в Constrictor — непрерывный рост тела.

## Запуск на Windows

Установите [Go](https://go.dev/dl/) версии 1.24 или новее. В PowerShell из папки проекта выполните команды.

```powershell
go test ./...
go build -trimpath -o snake.exe .
$env:PORT = '8080'
.\snake.exe
```

В другом окне проверьте, что сервис отвечает и возвращает поле `apiversion` со значением `1`.

```powershell
Invoke-RestMethod http://127.0.0.1:8080/
```

В Linux и macOS используйте `go build -trimpath -o snake .` и `PORT=8080 ./snake`.

## Локальная дуэль

Скачайте [Battlesnake CLI v1.2.3](https://github.com/BattlesnakeOfficial/rules/releases/tag/v1.2.3) и распакуйте архив для Windows. В примере `battlesnake.exe` находится в текущей папке. Для проверки можно взять второй экземпляр этого бота. В отдельном окне PowerShell запустите его на другом порту.

```powershell
$env:PORT = '8081'
.\snake.exe
```

В третьем окне запустите матч. Чтобы сыграть против другого бота, подставьте его имя и URL во вторую пару `--name` и `--url`.

```powershell
.\battlesnake.exe play -W 11 -H 11 -g standard -m standard --seed 42 --timeout 500 --name Snake --url http://127.0.0.1:8080 --name Opponent --url http://127.0.0.1:8081
```

Команда ниже измеряет время обработки `/move` внутри процесса с одним логическим процессором Go.

```powershell
go test -run '^$' -bench BenchmarkMoveWebhook -cpu 1 -benchmem
```

## Сравнение версий в Duels

В Standard 11×11 с двумя оставшимися змейками бот начинает с двух следующих ходов и углубляет поиск до шести ходов. Он пропускает ветки, которые уже не могут изменить выбор, и отводит поиску 30 мс. Если время заканчивается, бот использует ход из последнего завершённого расчёта или базовую оценку позиции.

В Royale бот проверяет, хватит ли здоровья, чтобы после входа в опасную зону дойти до еды или безопасной клетки. Когда остаются две змейки, он просчитывает до четырёх ходов с учётом текущей опасной зоны. В Constrictor он оценивает свободное пространство по веткам, через которые сможет пройти после следующего хода.

Для серии матчей используйте [Arena CLI v0.1.1](https://github.com/BattlesnakeOfficial/arena/releases/tag/cli-v0.1.1) и Python 3.9 или новее. Соберите опубликованную и новую версии в отдельные исполняемые файлы. В примере указаны 32 номера стартов. Для каждого из них скрипт меняет змейкам стартовые позиции и сравнивает версии друг с другом и с двумя фиксированными соперниками.

```powershell
python scripts/duel_bench.py --engine .\battlesnake.exe --baseline .\baseline.exe --candidate .\candidate.exe --first-seed 9000 --seeds 32 --report duel-results.json
```

Скрипт записывает победы, ничьи, поражения и номер старта каждого матча. Матчи, которые достигли лимита в 400 ходов и завершились вничью, он отмечает отдельно.

## Публикация

Для [Render Web Service](https://render.com/docs/web-services) подключите GitHub-репозиторий, выберите Go, задайте Build Command `go build -trimpath -o snake .`, Start Command `./snake` и Health Check Path `/`. Сервис использует переменную `PORT`, которую задаёт Render. Для рейтинговых игр нужен доступный между матчами HTTPS-адрес.

Откройте выданный HTTPS-адрес и проверьте JSON с номером версии. В [Arena](https://arena.battlesnake.com/) войдите через GitHub, зарегистрируйте змейку с этим адресом и вступите в Duels, Standard, Royale и Constrictor. В каждом режиме проверьте статус участия и откройте первый рейтинговый матч.
