# Domain Glossary

> Single vocabulary of Obol domain terms across Go backend, SQLite schema, React PWA, and Telegram bot.

| Term | Code / Entity | Definition and Usage Context |
|---|---|---|
| **User** | `users` | Single owner account authenticated by login + bcrypt password hash. |
| **Work Profile** | `work_profiles` | Independent work direction (e.g., *Монтажные работы*, *IT-разработка*, *Подработка*) with isolated data and configurable modules. |
| **Profile Settings** | `profile_settings` | Per-profile configuration: enabled sections, accounting model flags, custom order fields, statuses, and payment rules. |
| **Work Type / Catalog Item** | `work_types` | Named service/operation inside a profile with unit of measure, rate (`unit_price_cents`), optional description, and active flag. |
| **Work Entry / Timesheet Row** | `work_entries` | Factually completed work on a specific date, optionally linked to an order, storing an immutable rate snapshot (`unit_price_cents`, `total_cents`). |
| **Client** | `clients` | Client or organization scoped to a work profile. |
| **Order / Request** | `orders` | Client order, request, or task card with deadline, optional quoted price (`price_cents`, not counted as earned), status, and history. |
| **Order Status History** | `order_status_history` | Append-only audit log of order status transitions (`new`, `in_progress`, `pending`, `completed`, `cancelled`). |
| **Fixed Salary** | `salary_settings` / `salary_monthly_overrides` | Optional monthly base salary per profile with auto-accrual or per-month manual override. |
| **Additional Accrual** | `monthly_accruals` | Non-piecework payout/adjustment tied to a profile and calendar month (`bonus`, `travel`, `extra`, `adjustment`). |
| **Calendar Month** | `YYYY-MM` | Reporting period strictly spanning the 1st through the last calendar day of the month. |
| **Telegram Link** | `telegram_links` | Binding between an Obol user and a Telegram user ID, storing the currently selected active work profile. |
