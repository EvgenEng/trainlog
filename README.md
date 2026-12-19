# trainlog

[![ci](https://github.com/EvgenEng/trainlog/actions/workflows/ci.yml/badge.svg)](https://github.com/EvgenEng/trainlog/actions/workflows/ci.yml)

Дневник тренировок для терминала. Записывает подходы одной командой, считает объём и прогресс по неделям, хранит всё локально в одном файле.

> Проект в разработке. Сейчас готов каркас: сборка, версия, CI.

## Установка

Нужен Go 1.26 или новее.

```sh
go install github.com/EvgenEng/trainlog/cmd/trainlog@latest
```

Бинарник появится в `$(go env GOPATH)/bin`. Эта папка должна быть в `PATH`.

## Использование

```sh
trainlog --help
trainlog version
```

## Разработка

```sh
git clone https://github.com/EvgenEng/trainlog.git
cd trainlog
go test ./...
go run ./cmd/trainlog version
```

Линтер:

```sh
golangci-lint run
```

### Структура

```
cmd/trainlog/        точка входа
internal/cli/        команды и разбор аргументов
internal/buildinfo/  версия и метаданные сборки
```

## План

- [x] каркас, CI
- [ ] разбор записей вида `махи 16 5x20`
- [ ] хранилище на SQLite
- [ ] команды `add`, `today`, `log`, `undo`
- [ ] статистика по неделям и месяцам
- [ ] личные рекорды
- [ ] экспорт в CSV
- [ ] релизы с готовыми бинарниками

## Лицензия

[MIT](LICENSE)
