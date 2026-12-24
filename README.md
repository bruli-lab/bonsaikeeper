# bonsaiKeeper

bonsaiKeeper is a web application to manage a bonsai collection: the trees and their species, the products used on them, recurring care plans, and the history of everything done to each tree, with photos of its evolution.

It is being built in phases. This version contains the foundations (the web skeleton in Catalan and English, PostgreSQL with migrations, health checks, observability and deployment) user accounts, the species catalog, the products, the tree inventory, the photos, the care applications, their schedule, the ntfy reminders, the health cases and the tree work.

## Features

- Server-rendered web with `html/template` and Bootstrap 5.3, designed for the phone first, with light and dark themes that follow the system.
- Interface in Catalan and English. The language comes from the `locale` cookie, then from the browser `Accept-Language`, then `DEFAULT_LOCALE`. Both catalogs must have the same keys, or the app does not start.
- User accounts. On the first start, with no users, a setup page creates the owner account. Self registration is closed unless `REGISTRATION_ENABLED` is `true`.
- Login with email and password. Passwords are hashed with Argon2id and must have between 8 and 128 characters.
- Server-side sessions with an opaque token in an `HttpOnly`, `SameSite=Lax` cookie; only the SHA-256 of the token is stored. Changing the password closes the other sessions.
- Profile page to change the name, the timezone, the password and the automated watering dosing (litres of water per watering and millilitres of mix the dosing pump draws, 10 L and 60 ml by default).
- Roles: the first account is the administrator; the rest are members.
- A species catalog shared by every user, with species and bonsai cultivars (for example *Punica granatum 'Nejikan'* or *Pinus thunbergii 'Kotobuki'*), names in Catalan and English, family, group (conifers, broadleaf, tropical) and foliage. It starts with 125 entries.
- The species of each user are the species of their active trees; there is nothing to tick. The species page shows the whole catalog with search, an "only mine" filter and how many active trees the user has of each species.
- Only the administrator can add, edit or delete species of the catalog (`/admin/species`). A species that has trees, deleted ones included, cannot be deleted.
- Products (fungicides, insecticides, acaricides, fertilizers, biostimulants and others) with name, brand, type, composition, description, dose, application methods (spray, watering, granules, other), rotation family and most applications a year. It is not an inventory: there is no stock, price or purchase date.
- The administrator keeps a shared product catalog, and every user ticks the catalog products they use. Any user can also add own products, which only they can see, edit or delete. A catalog product that some user has ticked cannot be deleted. The catalog starts with 11 products: the fungicides and biostimulant of the spray routine (Sulfatodyo, Re-cobre, Bio-Rend, Duaxo, Aliette), the liquid fertilizer of the weekly bottle (Adob) and its complements (Fosfit, Calci, humic acids, micronutrients, Epsom salt).
- Tree inventory per user: name, species of the catalog, acquisition date, source (nursery, fellow hobbyist, online marketplace or social network such as Wallapop or Facebook, yamadori, cutting, seed, gift, other), status (active, sold, given away, dead) and notes. Trees are private to their owner. Adding an active tree is what makes its species one of the user's species; sold, given away or dead trees do not count. The list has search and filters by species and status, and shows only active trees by default.
- Deleting a tree only marks it as deleted (`trees.deleted_at`), after a confirmation dialog that explains what happens. The tree no longer shows in the tree list, the agenda, the alerts, the dashboard or the forms, and it leaves the planned works not done yet (a planned work left without trees is deleted). Its history (applications and works done), photos and cases are kept and still show in the history. A sold, given away or dead tree should change its status instead. The tree list links to the deleted trees (`/trees/deleted`), where a tree can be brought back (the planned works it left do not come back) or deleted for good after a second dialog: that deletes its works done and its photos and removes it from the applications, cases and treatment steps, which stay for the other trees.
- Photos of each tree, private to its owner. Several photos can be uploaded at once in JPEG, PNG or WebP, up to 20 MB and 50 megapixels each; HEIC is rejected with a message that explains how to change the iPhone camera format. The date comes from the EXIF data (or today) and can be changed, together with a caption. The EXIF orientation is applied. Every photo is stored three times in an S3-compatible object storage: the original, a medium size (1600 px edge) and a thumbnail (480 px edge), both in JPEG.
- The tree page shows the cover photo and a timeline of photos grouped by year; any photo can be chosen as the cover (by default, the newest one) and it is also the thumbnail of the tree list. A compare page shows two photos side by side, by default the oldest and the newest.
- Tapping a photo of the timeline, or the cover, opens it in a full screen gallery ([PhotoSwipe](https://photoswipe.com) 5, loaded from jsDelivr only on the tree page): swipe or use the arrow keys to move from photo to photo, pinch or click to zoom, and the info button opens the photo page to edit it. Without JavaScript, the photos are plain links to the photo page.
- With JavaScript, the browser uploads the photos one by one, shows the progress and keeps going after a failed photo; without JavaScript, the form sends up to 10 photos in one request.
- Every catalog or own product can have a photo of its label, which only who can edit the product can change. Deleting a product or an account deletes its photos; deleting a tree keeps them.
- Care applications: one product, or a mix of up to five products applied together (for example Sulfatodyo with Bio-Rend), each with its own dose (fertilizers or treatments such as fungicides or insecticides), applied on one day (past, today or planned for a later date) with one method (spray, watering, automated watering, granules or other) to the active trees of one or more species, with notes. The application keeps the trees that were active that day: a sold, given away or dead tree does not get it in its history, and a tree added later only gets the applications logged after it arrived. The same product cannot be listed twice in one application.
- Automated watering (fertigation): the products go into the mix a dosing pump injects into the watering. Each dose must be a single number per litre (`7 ml/L`, `1,5 g/L`) and the application keeps the litres of water and the millilitres of mix (taken from the profile, editable per application). The form, the cards and the reminders show the recipe: how much of each product (rate × litres) and how much water completes the mix. The pump can deliver at most mix ÷ litres ml/L (6 ml/L with 60 ml for 10 L), so if the products add up to more than that the application is rejected, telling whether each product would fit on its own (then apply them separately). Grams do not count towards the volume.
- The applications page groups them by month and filters them by date, type, product and tree (a mix matches the type or product of any of its products). The tree page shows its latest five applications, and the product page links to log one and to its applications. A product or a species used in an application cannot be deleted; deleting a tree removes it from its applications. When editing an application, the trees that did not get it can be unticked (none can be added).
- Weekly bottle («Ampolla setmanal»): the products go into a bottle (450 ml by default) that waters the tree for a week. Each dose is an absolute amount (`8 ml`, `5,4 g`); the water is the bottle minus the millilitres of the products (grams do not count), and if the liquids do not fit the application is rejected. The form, the cards and the history show the bottle recipe. Only the preparation of the bottle is logged, never the watering itself.
- Feeding plan («Pla d'adob»): weekly bottles for every active tree (the bottle feeds the watering system, so a new tree joins the plan by itself) on the weeks of the calendar year (Monday to Sunday; week 1 is the week of 1 January, so some years have 53 weeks), with a bottle volume and a preparation day (Monday by default). Each bottle has its products with their amounts, the weeks it is used and notes; a week can have only one bottle. The bottle form picks the weeks on a list grouped by month that shows the dates of each week (of the year being looked at, with arrows to other years) and greys out the weeks of the other bottles, so no week number has to be worked out. **Clone** copies a bottle's products and notes to change the doses and the weeks (the same fertiliser with 8, 24 or 32 ml, calcium always the same). Weeks without a bottle are rest weeks (winter). The plan repeats every year with the same weeks from the week it was created, until it is paused or deleted. The current week shows on the agenda, the calendar, the home week and the pages of the active trees like a scheduled application, on its preparation day: **Done** logs a «Ampolla setmanal» application for the trees ticked in the usual dialog (all the active trees, untick the ones that did not get it) and moves to the next week; **Tomorrow** postpones it. The plan page lists the weeks of one year with their dates and state (pending, done with a link to the application, or skipped, kept per year), where a week can be skipped or restored, and its bottles. Deleting the application of a done week from the history makes the week pending again. A paused plan has no weeks on the agenda and sends no reminders.
- Scheduled applications: a product or a mix of products with their doses, its species, method, the date of the next application and a repetition chosen like in a calendar app: does not repeat, weekly, every 2 weeks, monthly on the same day, on the same weekday (for example the first Saturday) or on the last weekday, yearly, or custom (every N days, weeks, months or years; several weekdays; ending never, on a date, after N times, or every year until a date). The yearly season repeats a series only during part of the year: for example Sulfatodyo every 4 weeks from 24 April to 19 June gives 24/4, 22/5 and 19/6, and after the last one the next date is 24 April of the next year (the same day and month as the first, whatever the weekday). A season can cross the new year. The agenda shows the overdue, today's, upcoming and paused ones. It can be filtered by product, and its **Calendar** view shows a month with every planned repetition (blue, dashed; overdue in red) and the applications already done (green), also filtered by product. The schedule page lists its next eight dates. **Done** logs the application in the history with the trees active that day; when a schedule covers more than one tree, **Done** opens a dialog with the trees grouped by species, all ticked, where the ones not treated are unticked (for example a palmatum whose buds were already opening) so they stay out of their history (without JavaScript it leads to the schedule page, which has the same list) and moves the next date by the repetition, counted from the scheduled date so the rhythm is kept (a monthly application due on the 31st falls on the last day of shorter months; a series that reaches its end date or its number of times is removed when the last one is done); **Tomorrow** postpones only that occurrence. A schedule can be edited, paused or deleted without touching the history. The application form can also schedule the next one ("repeats"), the tree page shows the upcoming ones of its species and the product page links to schedule it.
- Health («Malalties»): a case per health problem, with one or more trees (a pest that spreads is one case), the date it was noticed, the symptoms, the affected parts (leaves, needles, shoots, buds, trunk and branches, roots) and a diagnosis: a problem of the catalogue (its kind comes from it) or a free name with its kind (fungus, pest, bacteria, abiotic or unknown), suspected or confirmed. The diagnosis can change while the case is open and every change is kept in the follow-up, next to the dated observations with their trend (worse, same, better) and notes. Case photos are tree photos linked to the case: they show on the case and, with a «Cas» badge, in the tree timeline. Closing needs the date, a result per tree (cured, improved, no effect, worse, lost) and optionally what was learned; a closed case can be reopened (results cleared) but not changed. The tree page shows its open cases on top, its closed ones as health history and a «Té un problema» button; the dashboard counts the open cases. Deleting a case keeps its photos on the tree. While a case is open it can have treatment steps: schedules for some of its trees («Afegeix un pas») with the usual products, dose, method and repetition. They show in the agenda, calendar and reminders with a «Tractament» mark, «Fet» logs an application linked to the case, and the case page lists the pending steps and the applications done. Removing a tree from the case removes it from its steps; closing the case deletes the pending steps and keeps the applications. Each problem page shows what was learnt from the closed cases with that problem: the species hit, every treatment (products and method, how many times and how many days apart) with how many trees ended cured, improved or worse, the trees left untreated, and the closed cases with their lessons. An open case lists the three treatments that worked best and «Reutilitza aquest tractament» opens the step form already filled in with that treatment.
- Treatment suggestions on an open case: opening it can plan a reminder, a week later, to check the other active trees of the same species; a treatment step warns when a copper and a sulphur spray fall less than 7 days apart on the same tree, or an oil less than 21 days from either; and the case shows how many applications each tree has this year, done and planned, of the products with a yearly limit. They only warn. The rotation family (copper, sulphur, oil) and the most applications a year are set on each product; Re-cobre, Sulfatodyo and Duaxo (4 a year) come with them.
- Diagnosis suggestion («Suggereix un diagnòstic»): on an open case with photos, the button sends the 4 most recent case photos (the stored 1600 px JPEG), the species, affected parts, symptoms, days since it was noticed, the month and the user's problem catalogue to Claude (Anthropic API), which answers from 0 to 3 problems of the catalogue, each with a confidence (low, medium, high), why and what to check. **Aplica com a sospita** sets it as the case diagnosis, always as suspected; nothing changes without the user. The suggestion is stored per case with a fingerprint of the photos, trees, parts and symptoms sent: reopening the case shows it without calling Claude again, and when new photos or symptoms change the fingerprint the page says so and offers **Torna a suggerir**. **Descarta** hides a candidate the user knows is wrong; it stays listed as dismissed and the next requests tell Claude not to suggest it again for that case. An optional **tree context** text (care, place, recent work such as a repotting) goes with the request and is stored with the suggestion; on an up-to-date suggestion **Afegeix context i torna a suggerir** asks again only when that text changes, otherwise the app answers that the suggestion is up to date without calling Claude. Claude is never called on its own. Each user can ask `DIAGNOSIS_DAILY_LIMIT` suggestions a day (in their timezone). The instructions and the catalogue go first in the request with a prompt cache mark, so calls within five minutes read them from the cache. Without `ANTHROPIC_API_KEY` the button does not show.
- Problem catalogue (`/problems`): how to recognise each problem and what to do, in Catalan and English. It starts with 27 problems from the fungicide and insecticide spreadsheets (powdery mildew, anthracnose, rust, root rot, needle cast, olive peacock spot, botrytis, sooty mould, aphids, woolly aphid, scale, mealybug, whitefly, spider mite, caterpillars, olive pyralid, pine processionary, pine shoot moth, elm leaf beetle, vine weevil, fungus gnats and abiotic ones). The administrator edits the shared catalogue; any user adds own problems. A problem used by a case cannot be deleted.
- Tree work («Treballs»): the work done on each tree (structural or maintenance pruning, pinching, candle removal, defoliation, wiring on or off, transplanting, deadwood, layering («Acodo») or other, which needs notes) with its date and notes, listed in the **History** next to the applications and on the tree page. A work can be logged for several trees at once (one record per tree). A work can also be planned for a date and one or more trees, such as the next transplant or a pruning: it shows on the agenda, the calendar, the dashboard and the tree pages with a «Treball» mark; **Done** asks which trees you did when there is more than one, logs one work per ticked tree and keeps the rest pending on the same plan (the plan goes away when no tree is left); editing the plan adds or removes trees; and **Tomorrow** or a new date postpones it. A planned work can repeat **every year** («Cada any»): Done for some trees keeps them in the plan as done for this year, and when the last tree is done the plan moves to the same day of next year with every tree pending again (Tomorrow or a new date only moves this year). Planned works get ntfy reminders like the applications. **Usual works**: some species have works done every year at a given time (Mekiri, Mekaki and Hanuki of the Pinus thunbergii, the Pinus sylvestris, the Acer, the junipers, the fig and the oaks); the tree page lists the ones of its species (matched by the scientific name, cultivars included, or by the genus) with their range and how to do them, and «Planifica» plans one every year from a suggested date (the middle of the range), or adds the tree to the plan you already have from that template. The alerts offer the ones not planned yet (see Alerts). The templates come with the migrations and cannot be edited. A tree that is sold, given away, dead or deleted leaves its planned works (a plan left without trees is deleted) and keeps the ones done. An open health case can log and plan works for its trees too, such as a transplant once it has improved: they show on the case page and carry a «Cas» mark elsewhere, and closing the case (or removing a tree from it) deletes its planned works and keeps the ones done.
- Reminders («Recordatoris»): something to do that is neither an application nor a work on a tree, such as «buy akadama» or «look whether the olive can be transplanted». A reminder has a title, optional notes, a date, zero or more trees and the same repetition as the scheduled applications. It shows on the agenda (its own tab), the calendar, the dashboard week, the tree pages of its trees and the alerts, with a «Recordatori» mark and a bell, and gets an ntfy reminder like the other tasks. **Done** (today by default, or another date on its page) keeps a done reminder and moves a repeating one to its next date; **Tomorrow** or a new date postpones only this occurrence. The done reminders are listed only under the agenda tab (the latest 20, «Mostra'ls tots» for all) and on their case, never in the tree history. A health case can have reminders for its trees, added from the case page; closing the case deletes the pending ones and removing a tree from the case takes it out of them. A tree that is sold, given away, dead or deleted leaves its pending reminders, and a reminder left without trees is deleted (one created without trees stays). Deleting a reminder keeps the done ones. The old «Inspecció» work kind became a reminder: the migration turned the planned inspections into pending reminders and the logged ones into done reminders titled «Inspecció».
- Care rules («Què fer quan…»): what to apply when something happens (a pruning, pinching, candle removal, defoliation, transplant, deadwood, hail, a lot of rain, heat, a storm, a disease or other), for some species (their varieties included) or all of them, with the usual months, up to five products with their doses and a method, or only notes. Rules are private to each user and never send reminders. **Aplica-la ara** opens the application form filled in, with the active trees of those species to tick one by one, and warns when copper, sulphur or oil would be too close to another spray on those trees or how many applications a product with a yearly limit has. After logging a work of the last seven days, or doing a planned one, the page offers the rules that follow it for those trees. The tree page lists the rules of its species and the agenda the ones of the current month («Aquest mes, si cal…»). The migration gives nine starting rules to the first admin when there is one; a product, species or problem in a rule cannot be deleted. A rule can apply its products **instead of** another one: when a schedule of that product is due within seven days and shares trees, the form offers to skip it if every tree of the schedule is treated; if some are left, nothing is skipped and a link opens the schedule with those trees ticked. A disease rule can name a problem: **Obre un cas** opens a health case with its trees and problem and goes on to the first treatment step, filled in from the rule, and the open cases with that problem suggest it.
- Skip: **Omet aquesta vegada** on a scheduled application moves it to its next date, keeping its rhythm, and logs nothing. One that does not repeat is deleted, after a confirmation. On a feeding plan it skips that week.
- Navigation: the **Feines** (Tasks) menu has three tabs. **Agenda** is what you have to do: scheduled applications, planned works and reminders, as a list (with one tab for each) or a month calendar. **History** is everything done: applications and works together, grouped by month and filtered by dates, tree, what (everything, only applications, only works or one kind of work), product type and product (these two only keep applications). **Rules** is the care without a date (below). `/works` redirects to the history. The tree page shows its upcoming tasks (applications, works and reminders by date), a month calendar with only that tree's tasks (planned, overdue and done; the arrows move between months on the tree page) and its history (the latest ten applications and works) in three tabs, so the page stays short.
- Home dashboard: how many applications are due today, the scheduled applications, planned works and reminders of the next seven days (overdue ones included) with the **Done** and **Tomorrow** buttons, a month calendar with every application and work (planned, overdue and done; the arrows move between months on the home page), the last application of every active tree (the ones never cared or cared longest ago first) and the eight latest tree photos.
- Reminders on [ntfy](https://ntfy.sh): each user sets an ntfy topic and a time in the profile. On the day an application, a planned work, a reminder or the bottle of a feeding plan week is due the user gets one notification (🌱) at that time (in their timezone). The feeding plan one carries the week number, the bottle with its products and amounts, the water to add and the notes. It is not repeated the next days if the task is not done: only a new date (postponed, or the next occurrence of a schedule) sends a new one. The notification only informs: its one button, **Obre**/**Open**, opens the schedule, the planned work, the reminder or the feeding plan (on the year of the week) when `PUBLIC_URL` is set. Doing or postponing a task happens in the app, where a planned work for several trees asks which ones were done and keeps the others pending. Without `NTFY_URL` the app runs without reminders.
- Alerts («Avisos»): a bell in the top bar on the phone, and «Avisos» in the side menu on wider screens, counts what needs attention and `/alerts` lists it: tasks due today or not done, a task or a reminder postponed 3 times or more even if its new date has not come yet, a case with nothing noted in 14 days, an open case with treatments done and nothing pending, a wire on for 3 months, an active tree with no application nor work in 60 days, one with no photo in 6 months, an active tree with usual works of its species that are neither planned nor declined, and ntfy reminders that cannot be sent (since when, and whether ntfy cannot be reached or rejects them; it goes away with the next reminder that is sent or when the topic changes). The usual works alert opens `/trees/{id}/usual-works`: the works ticked, each with its date, «Planifica les marcades» plans the ticked ones every year and declines the others, and «No, gràcies» declines them all; declined works are not offered again but can still be planned from the tree page. The numbers (times postponed, days and months) are the defaults and each user can change them in the profile, under «Avisos». A postponement counts when «Demà» or «Ajorna» moves a task to a later day; doing it, skipping it («Omet aquesta vegada») or giving it another date in its form starts the count again. Alerts are worked out from the data every time (only the failure to send reminders is stored); due tasks have «Fet» and «Demà» on the alert, and «Amaga-ho» hides an alert until its situation changes (a new date, a new care, a new photo). Each alert shows once: hiding it does not touch the task.
- Rate limits on login (per email) and on every authentication form.
- PostgreSQL with embedded SQL migrations, applied on startup.
- Static files embedded in the binary, with content-hashed URLs and long-lived cache.
- Security headers (CSP, `nosniff`, `DENY` framing) and cross-origin protection for every form.
- Data export: the profile page downloads a ZIP (`GET /profile/export`) with the original photos in a folder per tree (and the product labels the user uploaded), the trees and the history in CSV (names and headers in the language of the interface; separated by `;` in Catalan and `,` in English) and every row of the user in JSON, with the shared catalogs it points to. Deleted trees are included; the password hash and the sessions never are. The ZIP is streamed with one photo in memory at a time. If the storage does not have some file, the ZIP lists it in `missing-photos.txt`; any other error cuts the download instead of leaving a broken file. It is a copy to keep and read: the app cannot import it.
- Automatic copy: each user can set in their profile an S3 of their own (address, region, bucket, folder, key and secret), how often to copy (only by hand, every day, week, two weeks, month or three months) and the time. The app uploads each original photo once (`photos/<id>.<ext>`) and the JSON document of the export (`data/<date>.json`, the 30 newest are kept); photos deleted in the app stay in the copy. Buttons test the connection and make a copy now, in the background. A failed copy shows an alert, is told once by ntfy and is retried every hour. The bucket must exist and the content is not encrypted. The secret is stored encrypted, never shown again and never exported. The app cannot restore a copy yet. Without `BACKUP_SECRET_KEY` the section does not show.
- OpenTelemetry traces for every request, and JSON logs.
- `GET /healthz` (liveness) and `GET /readyz` (the database answers).

## Architecture

Hexagonal architecture with DDD, CQS and an internal event bus, built on [go-core](https://github.com/bruli-lab/go-core).

| Package | Responsibility |
|---|---|
| `internal/config` | Environment configuration, validated at startup. |
| `internal/domain/user` | `User` aggregate and its value objects (email, name, password, timezone, role). |
| `internal/domain/species` | `Species` of the shared catalog and its value objects (scientific name, names, family, group, foliage). |
| `internal/domain/product` | `Product` (catalog or own) and its value objects (name, brand, type, composition, description, dose, methods). |
| `internal/domain/tree` | `Tree` of a user and its value objects (name, acquisition date, source, status, notes) and its cover photo. |
| `internal/domain/photo` | `Photo` of a tree or label of a product, and its value objects (file, format, size, date, caption). |
| `internal/domain/care` | `Application` of one or more products (`ProductDose`) to the active trees of some species, `Schedule` of the next application with its `Repeat`, `FeedingPlan` of numbered weekly bottles, and their value objects (date, method, dose, dosing, notes). |
| `internal/domain/health` | `Problem` of the catalogue (or own), `Case` of one or more trees with its `Diagnosis`, results and lessons, `Observation` of the follow-up, and their value objects (kind, certainty, trend, result, parts, date, texts). |
| `internal/domain/rule` | Care `Rule` of an owner: what triggers it, its species, months, products and method, and which kinds of work it follows. |
| `internal/domain/alert` | Alert rules: the kinds, their thresholds and the fingerprint that keeps a hidden alert hidden until its situation changes. |
| `internal/domain/memo` | `Memo` (a reminder of the agenda) with its title, trees, case and `Repeat`, and the `Done` reminder it leaves. |
| `internal/domain/work` | `Work` done on a tree and `Planned` work with its due date, and the work `Kind`. |
| `internal/domain/backup` | `Backup` settings of a user (destination, frequency, time) and the state of their copies: when the next one is due, retries and the reason of a failure. |
| `internal/domain/session` | Session tokens and sessions. |
| `internal/app` | Commands and queries (one file per handler) and the ports they use (`repositories.go`). |
| `internal/infra/password` | Argon2id password hasher. |
| `internal/infra/postgres` | Connection pool, embedded migrations (`migrations/`) and the user, session, species, product, tree, photo, application, schedule, feeding plan, problem, case, diagnosis suggestion, work, reminder, reminder failure and alert repositories, and the reader of the data export. |
| `internal/infra/secretbox` | AES-256-GCM encryption of the backup secrets, bound to their owner. |
| `internal/infra/imaging` | Image validation and processing: format detection, EXIF orientation and date, resizing and JPEG encoding, with a concurrency limit. |
| `internal/infra/objectstorage` | S3 client for the photo files (`photos/<id>/<size>`) and for the backup destination of each user. |
| `internal/infra/web` | HTTP handler: pages, authentication, profile, species, catalog administration, products, trees, photos, applications, agenda, tree work, reminders, health cases and problems, alerts, static files, health checks, language switch, rate limits and security headers. Templates in `views/`, assets in `static/`. |
| `internal/infra/web/i18n` | Translation catalogs (`locales/*.json`) and language negotiation. |
| `internal/infra/claude` | Claude client of the diagnosis suggestion (official Go SDK): adaptive thinking, structured JSON output, prompt caching of the instructions and catalogue, server-side refusal fallbacks on the models that support them. |
| `internal/infra/ntfy` | ntfy publisher of the reminders (markdown and an **Obre** `view` button). |
| `internal/infra/listener` | Event listeners: `PublishReminder`, `PublishWorkReminder` and `PublishMemoReminder` format a due application, planned work or reminder notification in the user's language and publish it. |
| `internal/infra/scheduler` | Ticker that finds the due reminders of schedules, planned works, agenda reminders and feeding plan weeks, sends them and marks them as sent only when ntfy accepted them. Another ticker makes the due backups, one at a time. |
| `internal/infra/tracing` | OpenTelemetry setup. |
| `cmd/bonsai-keeper` | Composition root. |

## Requirements

- Go 1.27.5 or later
- [Task](https://taskfile.dev)
- Docker, for the local environment and the infra and functional tests

## Configuration

All configuration comes from environment variables.

| Variable | Required | Default | Description |
|---|---|---|---|
| `SERVER_HOST` | yes | | Address of the web server, e.g. `:8080` |
| `LOG_LEVEL` | yes | | `debug`, `info`, `warn` or `error` |
| `DB_HOST` | yes | | PostgreSQL host |
| `DB_PORT` | no | `5432` | PostgreSQL port |
| `DB_NAME` | yes | | Database name |
| `DB_USER` | yes | | Database user |
| `DB_PASSWORD` | yes | | Database password |
| `DB_SSLMODE` | no | `disable` | `disable`, `allow`, `prefer`, `require`, `verify-ca` or `verify-full` |
| `DEFAULT_LOCALE` | no | `ca` | Language used when neither the cookie nor the browser asks for a supported one |
| `COOKIE_SECURE` | no | `true` | Send cookies only over HTTPS. Set it to `false` for local HTTP |
| `SESSION_TTL` | no | `720h` | Lifetime of a session |
| `DEFAULT_TIMEZONE` | no | `Europe/Madrid` | Timezone of new accounts (IANA name) |
| `REGISTRATION_ENABLED` | no | `false` | Let anyone create an account at `/register`. The first account is always created from the setup page |
| `SHUTDOWN_TIMEOUT` | no | `10s` | Grace period to finish requests on shutdown |
| `STORAGE_ENDPOINT` | yes | | URL of the S3-compatible object storage, e.g. `http://seaweedfs:8333` |
| `STORAGE_REGION` | no | `us-east-1` | S3 region |
| `STORAGE_BUCKET` | yes | | Bucket of the photos. It is created on startup if it does not exist |
| `STORAGE_ACCESS_KEY` | yes | | S3 access key |
| `STORAGE_SECRET_KEY` | yes | | S3 secret key |
| `PHOTO_CONCURRENCY` | no | `1` | How many photos are decoded at the same time. Each one can take a few hundred MB of memory |
| `PUBLIC_URL` | no | | Public address of the app, e.g. `https://bonsai.example.com`. Used for the link in the notifications |
| `NTFY_URL` | no | | ntfy server. Empty disables the reminders |
| `NTFY_USER` | with `NTFY_URL` | | ntfy user of the app: it publishes to the users' topics |
| `NTFY_PASSWORD` | with `NTFY_URL` | | Password of that user |
| `REMINDER_TICK` | no | `1m` | How often due reminders are checked |
| `REMINDER_TIMEOUT` | no | `30s` | Time limit of each check |
| `BACKUP_SECRET_KEY` | no | | Key that encrypts the backup secrets: 32 bytes in base64 (`openssl rand -base64 32`). Empty disables the automatic copy. If it changes, each user has to type their secret again |
| `BACKUP_TICK` | no | `30s` | How often due backups are checked |
| `ANTHROPIC_API_KEY` | no | | Claude API key. Empty disables the diagnosis suggestion |
| `DIAGNOSIS_MODEL` | no | `claude-opus-5-5` | Claude model of the suggestion, e.g. `claude-haiku-5-5` for a much cheaper one |
| `DIAGNOSIS_EFFORT` | no | `high` | `low`, `medium`, `high`, `xhigh` or `max` |
| `DIAGNOSIS_TIMEOUT` | no | `90s` | Time limit of a suggestion request |
| `DIAGNOSIS_DAILY_LIMIT` | no | `10` | Suggestions each user can ask a day. `0` means no limit |
| `DIAGNOSIS_API_URL` | no | `https://api.anthropic.com` | Claude API address (the functional tests point it to a fake server) |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | no | | OpenTelemetry collector endpoint (standard `OTEL_*` variables apply) |

## Running locally

The whole stack in containers, with [air](https://github.com/air-verse/air) rebuilding the app on every change:

```bash
task docker-up
```

Or only PostgreSQL, SeaweedFS, ntfy and Grafana LGTM in containers, and the app with `go run`:

```bash
cp .env.example .env
```

```bash
task run
```

The app is at http://localhost:8095, PostgreSQL at `localhost:5442`, the SeaweedFS S3 API at http://localhost:8345, ntfy at http://localhost:8097 and Grafana at http://localhost:3004. To try the reminders, set a topic in the profile and subscribe to it at http://localhost:8097.

## Development

| Task | Description |
|---|---|
| `task test` | Unit tests with race detector and coverage |
| `task test-infra` | Infrastructure tests against PostgreSQL, SeaweedFS and ntfy in testcontainers (Docker) |
| `task test-functional` | Builds the app and runs it end to end against PostgreSQL, SeaweedFS, ntfy (Docker) and a fake Claude API |
| `task coverage` | Opens the coverage report |
| `task generate` | Regenerates the moq mocks |
| `task fmt` / `task fmt-check` | Formats with gofumpt / fails if something is not formatted |
| `task lint` | golangci-lint |
| `task security` | govulncheck |
| `task check` | fmt, lint, security and unit tests |
| `task docker-up` / `task docker-down` / `task docker-logs` | Local stack with Docker Compose |

### Translations

Every text of the interface is a key in `internal/infra/web/i18n/locales/ca.json` and `en.json`. Templates read them with `{{.T "key"}}`. A new key must be added to both files.

### Migrations

Migrations are SQL files in `internal/infra/postgres/migrations`, named `<timestamp>_<name>.up.sql` and `.down.sql`. They are embedded in the binary and applied on startup. An applied migration is never edited: add a new one. The initial species catalog is inserted by the `species` migration the initial products by `product_catalog` and the initial problems by `health_catalog`; later changes are made from the web by the administrator.

## CI/CD

The GitHub Actions workflow runs on every pull request and on every push to `main`:

1. Format check and lint, unit tests, infra and functional tests, govulncheck and a Trivy scan of the repository.
2. On `main`, [semantic-release](https://semantic-release.gitbook.io) creates the version from the Conventional Commits.
3. The `arm64` image is built, scanned with Trivy and pushed to `ghcr.io/bruli-lab/bonsaikeeper`.
4. `manifests/deployment.yaml` is updated with the new tag, and ArgoCD deploys it to the cluster.

## Deployment

`manifests/` contains the Kustomize manifests: namespace, deployment, a `ClusterIP` service for the Cloudflare tunnel, and ExternalSecrets for the database credentials, the photo storage (the cluster SeaweedFS), the ntfy account, the Claude API key, the key that encrypts the backup secrets and the registry. The public address is `https://bonsai.bru-li.me` and the reminders use `https://ntfy.bru-li.me`. Photos are decoded one at a time (`PHOTO_CONCURRENCY=1`) with a 768 MiB memory limit and `GOMEMLIMIT=640MiB`, enough for a 50 MP photo. The app uses the cluster PostgreSQL. The container runs as a non-root user on a distroless image with a read-only root filesystem.

## License

See [LICENSE](LICENSE).
