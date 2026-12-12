---
name: "Obol — Дизайн-система"
description: "Утилитарная дизайн-система для персональной CRM учёта выполненных работ, табеля, начислений и аналитики заработка в светлой, тёмной и автоматической темах."
---

## Overview

**Obol** — персональный рабочий инструмент для ежедневного учёта выполненных работ, контроля оклада и начислений, а также анализа структуры дохода за календарный месяц (с 1-го по последнее число).

Визуальный характер строится на **утилитарной ясности и журнальной точности**: никаких декоративных градиентов, свечений или лишних украшений. Интерфейс ощущается как точный финансовый реестр и инженерный табель — плотная, но дышащая компоновка, чёткие 1px границы, моноширинные табличные цифры и мгновенно считываемая формула дохода (`Работы + Оклад + Начисления = Итого`). Поддерживаются три режима темы: **Светлая**, **Тёмная** и **Авто** (по системным настройкам устройства).

## Colors

Палитра **Crimson Brick & Sage**: глубокий кирпично-красный (`#B91C1C` / `#93000B`) задаёт акцент ключевым действиям и главному итогу, оливково-шалфейный (`#456818` / `#3F6212`) маркирует подтверждённые работы и положительную динамику, а тёплый каменный нейтрал (`#FFF8F5` / `#17130F`) убирает стерильность и снижает утомление глаз.

- **Primary**: Главные действия («Добавить работу», активные пункты навигации, фокусные показатели).
- **Secondary (Sage)**: Выполненные работы, положительные тренды, статус привязки Telegram и PWA.
- **Tertiary (Cobalt)**: Дополнительные начисления (премии, командировочные), вспомогательные графики.
- **Surface & Outline**: Многоуровневые тональные поверхности с деликатными 1px контурами вместо теней.

```yaml
colors:
  brand-crimson: "#B91C1C"
  brand-sage: "#3F6212"
  light:
    primary: "#93000B"
    on-primary: "#FFFFFF"
    primary-container: "#B91C1C"
    on-primary-container: "#FFCDC7"
    secondary: "#456818"
    on-secondary: "#FFFFFF"
    secondary-container: "#C2ED8D"
    on-secondary-container: "#1E3700"
    tertiary: "#00497F"
    on-tertiary: "#FFFFFF"
    tertiary-container: "#0061A6"
    on-tertiary-container: "#C1DBFF"
    error: "#BA1A1A"
    on-error: "#FFFFFF"
    error-container: "#FFDAD6"
    on-error-container: "#93000A"
    background: "#FFF8F5"
    on-background: "#1F1B17"
    surface: "#FFF8F5"
    surface-dim: "#E2D8D2"
    surface-bright: "#FFF8F5"
    surface-container-lowest: "#FFFFFF"
    surface-container-low: "#FCF2EB"
    surface-container: "#F6ECE6"
    surface-container-high: "#F0E6E0"
    surface-container-highest: "#EAE1DA"
    on-surface: "#1F1B17"
    surface-variant: "#FFDAD6"
    on-surface-variant: "#5B403D"
    outline: "#8F6F6C"
    outline-variant: "#E4BEB9"
    inverse-surface: "#342F2B"
    inverse-on-surface: "#F9EFE8"
    inverse-primary: "#FFB4AB"
  dark:
    primary: "#FFB4AB"
    on-primary: "#690005"
    primary-container: "#B91C1C"
    on-primary-container: "#FFCDC7"
    secondary: "#A9D477"
    on-secondary: "#1E3700"
    secondary-container: "#305201"
    on-secondary-container: "#C5F090"
    tertiary: "#A0CAFF"
    on-tertiary: "#003259"
    tertiary-container: "#0061A6"
    on-tertiary-container: "#C1DBFF"
    error: "#FFB4AB"
    on-error: "#690005"
    error-container: "#93000A"
    on-error-container: "#FFDAD6"
    background: "#17130F"
    on-background: "#EAE1DA"
    surface: "#17130F"
    surface-dim: "#17130F"
    surface-bright: "#3E3834"
    surface-container-lowest: "#110D0A"
    surface-container-low: "#1F1B17"
    surface-container: "#231F1B"
    surface-container-high: "#2E2925"
    surface-container-highest: "#393430"
    on-surface: "#EAE1DA"
    surface-variant: "#5B403D"
    on-surface-variant: "#E4BEB9"
    outline: "#AB8985"
    outline-variant: "#5B403D"
    inverse-surface: "#EAE1DA"
    inverse-on-surface: "#342F2B"
    inverse-primary: "#B91C1C"
```

## Typography

Трёхшрифтовая система с полной поддержкой кириллицы: **Montserrat** для геометрических заголовков и крупных финансовых показателей, **Onest** для основного интерфейса и таблиц (высокая читаемость на малых кеглях) и **Roboto Mono** для сумм, тарифов, количества и дат с обязательным `tabular-nums`.

```yaml
typography:
  display-lg:
    fontFamily: "Montserrat"
    fontSize: 40px
    fontWeight: 700
    lineHeight: 48px
    letterSpacing: -0.5px
  display-lg-mobile:
    fontFamily: "Montserrat"
    fontSize: 28px
    fontWeight: 700
    lineHeight: 34px
    letterSpacing: -0.25px
  headline-lg:
    fontFamily: "Montserrat"
    fontSize: 24px
    fontWeight: 700
    lineHeight: 30px
    letterSpacing: -0.2px
  headline-md:
    fontFamily: "Montserrat"
    fontSize: 18px
    fontWeight: 600
    lineHeight: 24px
    letterSpacing: 0px
  title-md:
    fontFamily: "Onest"
    fontSize: 16px
    fontWeight: 600
    lineHeight: 22px
    letterSpacing: 0px
  body-md:
    fontFamily: "Onest"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 20px
    letterSpacing: 0px
  body-sm:
    fontFamily: "Onest"
    fontSize: 12px
    fontWeight: 400
    lineHeight: 16px
    letterSpacing: 0px
  label-lg:
    fontFamily: "Onest"
    fontSize: 14px
    fontWeight: 600
    lineHeight: 18px
    letterSpacing: 0.1px
  label-sm:
    fontFamily: "Onest"
    fontSize: 11px
    fontWeight: 600
    lineHeight: 14px
    letterSpacing: 0.3px
  mono-lg:
    fontFamily: "Roboto Mono"
    fontSize: 20px
    fontWeight: 600
    lineHeight: 26px
    letterSpacing: -0.2px
  mono-md:
    fontFamily: "Roboto Mono"
    fontSize: 14px
    fontWeight: 500
    lineHeight: 20px
    letterSpacing: 0px
  mono-sm:
    fontFamily: "Roboto Mono"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 16px
    letterSpacing: 0px
```

## Layout & Spacing

Компактная утилитарная сетка с шагом **4px**. На десктопе используется 12-колоночная сетка с фиксированной левой навигационной панелью (`240px`) и отступами страницы `24px`. На смартфоне (PWA) — одноколоночный поток с отступами `16px`, верхней компактной шапкой и нижней панелью навигации (Tab Bar). Расстояние между карточками в сетке — `12px`, внутренние отступы карточек — `16px`.

```yaml
spacing:
  xs: 4px
  sm: 8px
  md: 12px
  lg: 16px
  xl: 24px
  2xl: 32px
  section: 24px
```

## Elevation & Depth

Используется стратегия **Crisp Hairline & Tonal Layers**: глубина передаётся ступенями тональных поверхностей (`surface` → `surface-container-low` → `surface-container-lowest`) и тонкими `1px` границами `outline-variant`. Тени, размытие фона (`backdrop-blur`) и стеклянные эффекты не применяются.

## Shapes

Строгая геометрия со сдержанным скруглением: карточки `12px`, кнопки и поля ввода `8px`, бейджи и мелкие теги `4px`, переключатели и статусные индикаторы `9999px`.

```yaml
rounded:
  sm: 4px
  DEFAULT: 8px
  md: 12px
  lg: 16px
  full: 9999px
```

## Motion & Micro-interaction

Быстрая и сдержанная анимация: отклик кнопок и вкладок за `100ms`, появление модальных окон и выпадающих списков за `200ms`. Никаких циклических анимаций, пульсаций или декоративных переходов; уважаем `prefers-reduced-motion`.

```yaml
motion:
  state-change:
    duration: 100ms
    delay: 0ms
    timingFunction: ease-out
  surface-enter:
    duration: 200ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
  surface-exit:
    duration: 150ms
    delay: 0ms
    timingFunction: cubic-bezier(0.3, 0, 1, 1)
```

## Voice & Content Strategy

- **Тон**: Деловой, спокойный, точный. Без канцелярита и без пафоса.
- **Терминология**: Используются единые термины: *Табель*, *Виды работ*, *Проделанная работа*, *Начисления*, *Справочник*, *Дашборд*, *Настройки*.
- **Действия**: На кнопках — конкретные глаголы (*«Добавить запись»*, *«Экспорт в CSV»*, *«Скачать базу»*).
- **Числа и периоды**: Суммы в белорусских рублях (`4 280,50 BYN`), пробел как разделитель тысяч, запятая для копеек, календарный месяц строго с 1-го по последнее число (*«1 – 31 декабря 2026»*).

## Components

Component implementations live as individual HTML sticker sheet files in
`components/`. Each file contains the canonical, styled HTML components with
`<!-- COMPONENT: name -->` comment markers. Read each file before use.

- **Badge** → `@components/badge.html` — `badge-numeric`, `badge-dot`
- **Button** → `@components/button.html` — `button-primary`, `button-icon`, `button-with-icon`
- **Card** → `@components/card.html` — `card-elevated`, `card-action`, `card-interactive`, `card-interactive-2`
- **Tabs** → `@components/tabs.html` — `tabs-horizontal`, `tabs-with-icon`
- **Typography** → `@components/typography.html` — `typography-display`, `typography-body`, `typography-label`
