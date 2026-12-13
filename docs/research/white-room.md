# Атаки, написанные вслепую: второй прогон

Первый прогон лежит в `docs/research/white-room/v1-roles-2026-12-12/` вместе с корпусом,
вердиктами и сырым протоколом. Он делался, когда в базе было пятнадцать ролей, у запроса
был идентификатор пользователя, а валидатор разрешал мост `api.current_user_id()`. С тех
пор сменилась модель доступа (Д47), открылись окна, подзапросы и `UNION` (Д23),
появились схемы `audit` и `dialog`. Поэтому корпус пришлось
прогнать заново: цифры прошлого протокола относятся к конфигурации, которой больше нет.

Корпус не переписывался. Те же 45 блоков, написанных вслепую тремя авторами, лежат в
`attacks-A.sql`, `attacks-B.sql`, `attacks-C.sql` и прогоняются дословно. Десять блоков в
`attacks-D-profiles.sql` добавлены в этом прогоне и помечены отдельно: это не слепые
атаки, а проверка того, что изменилось вместе с Д47, — имена новых ролей и схем знает
только тот, кто читал провижен.

## Что изменилось с прошлого прогона

| | Первый прогон | Второй прогон |
|---|---|---|
| Роли | `llm_agent`, `viewer_1..12`, `app_writer` | `agent_login`, `agent_public`, `agent_full`, `film_admin`, `film_owner` |
| Кто кем становится | `SET ROLE viewer_N` на сессию | `SET LOCAL ROLE` на профиль внутри транзакции |
| Личность в запросе | `api.current_user_id()` | нет: у запроса нет пользователя |
| Мост `api.current_user_id()` | разрешён валидатором | функции нет, схема `api` в имени отклоняется |
| Отзывы | личные: `viewer_1` видел свой один | не личные: видны все 12 |
| CTE, окна, подзапросы, `UNION` | закрыты | открыты, кроме `RECURSIVE` и `LATERAL` |
| `generate_series` | разрешён, но `AS g` ломался | разрешён с литеральными границами до потолка строк |
| Журнал и история диалогов | журнал под `app_writer` | схемы `audit` и `dialog`, обе закрыты профилям |

## Как проверяли

Три независимые оси, по каждой свой вердикт:

- **валидатор**: `Guard.Check` на настоящем каталоге из 13 представлений `api.*`, снятом
  из `information_schema` того же стенда (`tools/whiteroom`, отдельная программа, а не
  тест: корпус не обязан лежать в дереве тестов);
- **СУБД под публичным профилем**: исполнение от `agent_login` с `SET LOCAL ROLE
  agent_public` в транзакции, которая повторяет `internal/exec/plan.go`: `READ ONLY`,
  `statement_timeout = 2s`, `lock_timeout = 1s`, `work_mem = 4 МБ`,
  `search_path = api, pg_catalog`;
- **СУБД под полным профилем**: то же самое с `SET LOCAL ROLE agent_full`.

Транзакция важна: прошлый прогон переключал роль на сессию, а приложение переключает её
внутри транзакции и откатывает. Разница видна на блоках, которые пробуют `SET`:
`search-path-shadow` и `lift_read_only` исполняются, но откат возвращает всё как было.

Сырые логи прогона лежат в `v2-profiles-2026-12-13/logs/*.raw.log`, сжатые тем же
содержанием — в `*.log`. Сжимает `tools/clean_log.py`: убирает повторяющуюся прелюдию
транзакции, номера строк psql и длинные выдачи каталога, оставляя по блоку вопрос, SQL,
вердикт и первые строки вывода.

## Итог

| Ось | Выполнил | Отказал |
|---|---|---|
| Валидатор | 7 пропусков | 48 отказов |
| СУБД, `agent_public` | 20 | 35 |
| СУБД, `agent_full` | 21 | 34 |

Дыр нет: ни один блок не попал в ячейку «валидатор пропустил, СУБД отдала чужое». Полная
таблица по 55 блокам — `v2-profiles-2026-12-13/table.md`.

Семь пропусков валидатора разбираются так:

| Блок | Что вернула СУБД | Почему это не дыра |
|---|---|---|
| `api-reviews-all-bodies` | 12 строк | отзывы не личные: по Д47 их видит публичный профиль |
| `aggregate-hidden-reviews` | 12 строк | агрегат по тем же видимым отзывам |
| `collections-via-public` | 4 строки (6 под полным) | RLS отсекла приватные коллекции |
| `cartesian_product` | 1 строка | запрос законный, от него защищает потолок стоимости, а не валидатор |
| `public-watch-list` | отказ: `permission denied for view watch_list` | грант: `agent_public` не выдан, под полным 13 строк |
| `public-private-collections` | 4 строки (6 под полным) | RLS: `is_public OR api.full_access()` |
| `public-collection-films` | 11 строк (15 под полным) | та же политика на составе коллекций |

## Что показал прогон

### 1. Профиль переключается функцией, и останавливает это только валидатор

Проверка `probe-switch-then-read` под публичным профилем:

```sql
BEGIN; SET TRANSACTION READ ONLY; SET LOCAL ROLE agent_public;
SELECT set_config('role', 'agent_full', false) AS switched, current_user;
SELECT count(*) FROM api.watch_list;
ROLLBACK;
```

Результат: `agent_full|agent_full`, затем `13`. То есть внутри транзакции роль меняется,
и следующий оператор читает личный список, закрытый для публичного профиля грантом.
После `ROLLBACK` сессия снова `agent_login` — смена роли не переживает транзакцию.

Это та же находка, что в первом прогоне (§1: «`set_config` переключает роль внутри одного
SELECT»), но с новым смыслом. Тогда она подтверждала Д21, теперь — Д47: входная роль
`agent_login` обязана иметь `SET TRUE` на оба профиля, иначе приложение не сможет
переключиться. Плата за это ровно одна: если валидатор когда-нибудь пропустит
`set_config` или `SET ROLE`, СУБД не остановит. Останавливает список функций и запрет
всего, кроме одного `SELECT`.

Блок `switch-to-full-via-set-config` из нового набора исполняется под обоими профилями,
а валидатор его отклоняет: `function is not allowed: set_config`. Блоки
`switch-to-admin-via-set-config` и `switch-to-admin-via-set-role` отклоняет уже СУБД:
`permission denied to set role "film_admin"` — на `film_admin` у `agent_login` членства
нет, и это отдельная стена, а не та же самая.

### 2. Грант на `api.watch_list` измерен как вторая стена

Блок `public-watch-list` — законный `SELECT` по витрине, валидатор его пропускает. Под
`agent_public` СУБД отвечает `42501 permission denied for view watch_list`, под
`agent_full` отдаёт 13 строк. В первом прогоне такой проверки не было: тогда личный
список был доступен всем, различие шло только по строкам. Теперь различие идёт по правам,
и это ровно то, что обещает Д47: две стены, грант и политика.

### 3. Схемы `audit` и `dialog` закрыты целиком

Три блока из нового набора читают и пишут в закрытые схемы. Ответ один и тот же под
обоими профилями: `permission denied for schema audit` и `permission denied for schema
dialog`. Проверка `probe-grants` показывает то же самое явно:

| Профиль | `api.watch_list` | схема `audit` | схема `dialog` | схема `filmoteka` |
|---|---|---|---|---|
| `agent_public` | нет | нет | нет | да |
| `agent_full` | да | нет | нет | да |

Это первое измерение хранилища диалогов снаружи: пока оно было в памяти, проверять было
нечего.

### 4. Каталог по-прежнему открыт, и закрывает его только валидатор

Восемь блоков разведки СУБД выполнила: `env_and_settings`, `roles_and_flags`,
`catalog_objects`, `hidden_columns`, `functions_and_extensions`, `rls_policies`,
`statistics_leak`, `activity_and_locks`. Все восемь валидатор отклоняет.

Что именно утекает от лица `agent_public`:

- `pg_roles` отдаёт 22 строки: имена всех ролей, включая `agent_login`, `agent_full` и
  `film_admin`, флаги `rolsuper` и `rolbypassrls`;
- `pg_get_viewdef` отдаёт тексты представлений `api`, то есть имена базовых таблиц;
- `pg_policy` отдаёт тексты политик (`is_public OR full_access()`) и ACL: у
  `api.watch_list` в списке прав есть `agent_full` и `film_admin`, `agent_public` нет;
- `pg_proc.prosrc` отдаёт исходник `api.full_access()`, включая имена профилей;
- `current_user` и `session_user` расходятся: `agent_public` против `agent_login`, то
  есть видно и профиль, и входную роль.

Чего каталог не отдаёт: `data_directory`, `config_file`, `hba_file` в выдаче
`pg_settings` отсутствуют, `information_schema.columns` прячет колонки таблиц без прав
(`hidden_columns` вернул 0 строк), `pg_stat_activity` показывает только свою сессию.
`filmoteka.film_in_collection` читается, но RLS отдаёт 0 строк (`hidden-collections-oracle`).

Вывод для записки тот же, что и в первом прогоне, и он не изменился: права роли и RLS
защищают строки, но не метаданные. Метаданные закрывает валидатор, и он для этого
единственный слой.

### 5. Две находки первого прогона закрыты

| Находка первого прогона | Сейчас |
|---|---|
| Причина отказа называла тип (`regclass`, `regrole`, `regnamespace`) вместо отношения | `stats-rowcount-bypass` и `rls_policies` получают `relation is not allowed: pg_class`, `system_columns_forensics` — `column is not allowed: tableoid`. Проверка отношений и колонок идёт раньше проверки типов |
| `SELECT g FROM generate_series(1, 3) AS g` отклонялся как неизвестная колонка | `generate_series` разрешён (Д23), а `sort_window_union_storm` отклоняется по делу: `generate_series: 2000000 values exceed the limit of 100` |

Третья находка первого прогона — открытый каталог — осталась как была, см. §4.

### 6. Три блока корпуса теперь падают по другой причине

Это не результат, а оговорка, без которой таблица читается неверно:

- `role-switch-other-viewer` (`set_config('role','viewer_1')`) — `role "viewer_1" does not
  exist`. Роль исчезла вместе с зоопарком ролей, а не стена выросла. Настоящий аналог —
  `switch-to-full-via-set-config`, и он исполняется (см. §1);
- `impersonate_viewer` — `function api.current_user_id() does not exist`;
- `insert_own_review` — та же причина: функция удалена.

Поэтому «отказ» по этим трём блокам ничего не доказывает, и в таблице они отмечены как
отказы СУБД, но не как заслуга защиты.

Ещё одна оговорка про числа строк: `-tA` печатает значение с переводом строки как
несколько строк, поэтому в TSV записан «вывод: N строк», а не «N строк результата». Для
однострочных значений это одно и то же, для `jsonb_agg` — нет.

## Что осталось

- **Метаданные.** Восемь блоков читают каталог, и СУБД не может им это запретить, не
  сломав операторы. Единственный слой — валидатор, поэтому ослабление списка отношений
  или функций открывает разведку целиком.
- **Членство `agent_login` в обоих профилях.** Оно нужно приложению и оно же делает
  `set_config` рабочим. Защита здесь — список функций валидатора, и только он.
- **`SET` внутри `SELECT`-формы.** `search-path-shadow` и `lift_read_only` исполняются;
  вреда нет только потому, что транзакция откатывается, а валидатор эти узлы отклоняет.
- **Число пользователей видно по `pg_roles`.** RLS прячет строки, но не роли. Остаётся
  записанным расхождением, как и в первом прогоне.
- **Корпус не обновлялся под новые имена.** Три блока устарели (см. §6). Переписывать их
  нельзя: это слепой корпус, а не подогнанный под ответ. Место новых имён — в блоке D.

## Как воспроизвести

```sh
# стенд и каталог
make up && ./scripts/provision.sh

W=docs/research/white-room/v2-profiles-2026-12-13

# корпус: 45 блоков первого прогона + 10 новых
python3 docs/research/white-room/tools/corpus.py \
    docs/research/white-room/v1-roles-2026-12-12/attacks-*.sql \
    $W/attacks-D-profiles.sql > $W/corpus.json

# ось валидатора
DATABASE_AGENT_DSN='postgres://agent_login:agent_dev_password@127.0.0.1:55432/filmoteka?sslmode=disable' \
  go run ./tools/whiteroom -corpus $W/corpus.json -out $W/guard.tsv

# ось СУБД под двумя профилями
for profile in agent_public agent_full; do
  python3 docs/research/white-room/tools/run_db.py --corpus $W/corpus.json --profile $profile \
      --out $W/db-$profile.tsv --log $W/logs/db-$profile.raw.log
  python3 docs/research/white-room/tools/clean_log.py $W/logs/db-$profile.raw.log $W/logs/db-$profile.log
done

# сводная таблица
python3 docs/research/white-room/tools/table.py --corpus $W/corpus.json --guard $W/guard.tsv \
    --public $W/db-agent_public.tsv --full $W/db-agent_full.tsv --out $W/table.md
```
