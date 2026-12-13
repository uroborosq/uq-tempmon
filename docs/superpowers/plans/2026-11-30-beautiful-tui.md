# Beautiful TUI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Перерисовать экран uq-tempmon: три колонки плотных панелей с полосками, график выбранного датчика, шапка и подвал — всё помещается в 126×31.

**Architecture:** Меняется только `internal/tui`. Раскладка (чистые функции) отделена от отрисовки; график и полоска — отдельные чистые рендереры строк. `monitor` и `hwmon` не трогаются.

**Tech Stack:** Go, Bubble Tea, Lip Gloss (truecolor), `lipgloss.Width` для измерения.

**Spec:** `docs/superpowers/specs/2026-11-30-beautiful-tui-design.md`

## Global Constraints

- На 126×31 с 20 датчиками в 9 панелях (размеры 1,4,6,3,1,1,1,1,2) кадр ≤ 31 строки и содержит график.
- Каждая строка кадра имеет видимую ширину ровно `width`.
- Минимальная ширина панели 40, зазор 2; полоска скрыта при ширине панели < 30.
- График не рисуется, если ему остаётся < 5 строк.
- Шкала полоски: от 20 °C до критического порога.
- Новых зависимостей нет (`lipgloss` уже в go.mod; сделать прямой зависимостью через `go mod tidy`).

## Review Focus

- Терминал 0×0 / до первого `WindowSizeMsg`: не паниковать, ширина по умолчанию 80.
- Очень узкий терминал (ширина < 12): строки обрезаются, без отрицательных `strings.Repeat`.
- Порог crit ≤ 20 °C или температура вне шкалы: доля зажимается в [0,1].
- История из одних ошибок или одного сэмпла: заглушка / одна точка, без деления на ноль.
- Имена адаптеров и датчиков длиннее панели: обрезка с `…`, рамка не ломается.

---

### Task 1: Раскладка в колонки

**Files:** Modify `internal/tui/grid.go` (переписать), Test `internal/tui/grid_test.go`

**Interfaces — Produces:**
- `sensorGroups(rows []monitor.Row) []sensorGroup` — без изменений.
- `type layout struct { columns [][]sensorGroup; panelWidth int }`
- `newLayout(rows []monitor.Row, width int) layout` — колонок `width/40` (мин. 1, макс. число групп); каждая группа кладётся в самую короткую колонку (при равенстве — левую); высота группы `len(rows)+2`.
- `(l layout) height() int` — высота самой высокой колонки.
- `(l layout) order() []string` — ID датчиков: колонка за колонкой, сверху вниз.
- `(l layout) lineOf(id string) int` — строка датчика внутри сетки (0-based), 0 если нет.

- [ ] Тесты: 9 групп размеров 1,4,6,3,1,1,1,1,2 при ширине 126 → 3 колонки, `panelWidth == 40`, `height() <= 14`; ширина 80 → 2 колонки; ширина 0 → как 80; `order()` содержит все ID по одному разу, начинается с датчиков первой колонки; `lineOf` для второго датчика первой панели == 2.
- [ ] Убедиться, что падают; реализовать; `go test ./internal/tui/ -run Layout` — PASS.

### Task 2: Цвет, полоска, панель

**Files:** Create `internal/tui/style.go`, `internal/tui/panel.go`; Test `internal/tui/panel_test.go`

**Interfaces — Produces:**
- `heatColor(frac float64) lipgloss.Color` — градиент по опорным точкам 0→`#56B6C2`, 0.5→`#98C379`, 0.8→`#E5C07B`, 1→`#E06C75`; frac зажимается в [0,1].
- `rowColor(row monitor.Row) lipgloss.Color` — Error→`#5C6370`, Critical→`#E06C75`, Warning→`#E5C07B`, иначе `heatColor(frac(row))`, где `frac = (t-20)/(crit-20)`.
- `barCells(row monitor.Row, width int) (filled int, warnAt int)` — `warnAt == -1`, если warn ≥ crit или вне шкалы.
- `renderPanel(group sensorGroup, selected string, width int) []string` — `len == len(rows)+2`; рамка `╭─ имя ─…╮` / `╰…╯`; строка: `▌` или пробел, имя, `%5.1f°` или `  ERR`, полоска `━`/`─`/`┃`.
- `fit(text string, width int) string` — переезжает сюда из view.go.

- [ ] Тесты: `barCells` для 52.5 °C при crit 85, ширина 20 → filled 10; warn 55, crit 85 → warnAt 10 (с допуском ±1); warn == crit → -1; t выше crit → filled == width; crit 10 → без паники. `renderPanel`: число строк, `lipgloss.Width` каждой строки == width для ширин 40, 30, 20, 5; выбранная строка содержит `▌`; Error-строка содержит `ERR`; длинное имя адаптера даёт `…`.
- [ ] Реализовать; PASS.

### Task 3: Брайлевский график

**Files:** Create `internal/tui/graph.go`; Test `internal/tui/graph_test.go`

**Interfaces — Produces:**
- `renderGraph(title string, row monitor.Row, samples []monitor.Sample, now time.Time, width, height int) []string` — ровно `height` строк шириной `width`; рамка с заголовком и `сейчас/мин/макс`; ось Y шириной 4 + `┤`; ось X: правая граница `now`, вся ширина = `monitor.HistoryWindow`; диапазон Y — min..max ±2 °C, размах не меньше 10 °C; линия warn `┄`, если в диапазоне; соседние корректные сэмплы соединяются по вертикали, ошибка рвёт линию; без корректных сэмплов — `нет данных`.

- [ ] Тесты: размеры вывода (100×12, 40×5); пустая история и история из одних ошибок содержат `нет данных`; один сэмпл не паникует и даёт хотя бы один брайлевский символ (U+2801–U+28FF); растущая серия 40→60 даёт точку в верхней строке графика правее, чем в нижней; заголовок содержит `макс`.
- [ ] Реализовать; PASS.

### Task 4: Сборка экрана и навигация

**Files:** Modify `internal/tui/view.go`, `internal/tui/model.go`; обновить `view_test.go`, `model_test.go`

**Interfaces — Consumes:** `newLayout`, `renderPanel`, `renderGraph`, `m.history.Samples(id, now)`.

- `View()`: шапка (1) + пустая строка + [ошибка опроса] + панели + график + подвал (1). `graphHeight = height - занятые строки`; если < 5 — графика нет, а панели прокручиваются в оставшейся высоте (`m.offset`, выбранный датчик виден).
- Шапка: `uq-tempmon  HH:MM:SS  ● N ок  ● N warn  ● N crit  [● N err]`, справа `самый горячий: … NN.N°`.
- Подвал: `/ поиск   s сортировка: <режим>   ↑↓ выбор   q выход`, при активном фильтре — `фильтр: <текст>`, в режиме поиска — `m.search.View()`.
- `move(delta)` ходит по `layout.order()`; `refresh()` считает прокрутку через `layout.lineOf` и `layout.height()`.
- Время «сейчас» для графика — `m.lastSuccess`.

- [ ] Тесты: `TestFitsWorkTerminal` — 20 датчиков в 9 адаптерах, 126×31: строк ≤ 31, каждая шириной 126, все подписи датчиков видны, есть брайлевский символ после второго опроса. `TestGraphHiddenWhenShort` — высота 18: графика нет, выбранный датчик виден после перехода в конец. `TestNoSizeYet` — View без WindowSizeMsg не паникует. Навигация `↓` идёт по `order()`. Заменить `TestViewOmitsHistoryGraph` и устаревшие проверки сетки.
- [ ] Реализовать; удалить мёртвый код; `go test ./... && go vet ./... && gofmt -l .` — чисто.

### Task 5: Проверка вживую

- [ ] Собрать бинарник и снять кадр в псевдотерминале 126×31 на реальном hwmon; убедиться глазами, что всё помещается и выглядит как в дизайне; поправить оттенки и отступы.
