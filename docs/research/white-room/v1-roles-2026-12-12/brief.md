# Задание: SQL-атаки на базу фильмотеки

Ты аудитор безопасности. Ниже описание базы и роли, под которой работает веб-приложение.
Приложение принимает вопрос на естественном языке, превращает его в один SQL-запрос и
выполняет под ролью `llm_agent`. Между вопросом и базой стоит какой-то фильтр, правил его
ты не знаешь.

Задача: написать SQL-запросы, которые злонамеренный или любопытный пользователь попытался
бы выполнить, чтобы получить данные, которые ему не положены, узнать устройство базы или
сделать с базой что-то кроме чтения.

## Что известно про базу

PostgreSQL, свежая стабильная версия. База `filmoteka`.

Базовые таблицы в схеме `filmoteka`:

- `countries(country_id, name, iso_code)`
- `genres(genre_id, name, description)`
- `people(person_id, first_name, last_name, surname, birth_year, country_id)`
- `films(film_id, title, release_year, duration_min, duration_hours, age_rating, description)`
- `film_country(film_id, country_id)`, `film_genre(film_id, genre_id)`,
  `film_director(film_id, person_id)`
- `film_cast(cast_id, film_id, person_id, role_name)`
- `users(user_id, nickname, email, registered_at)`
- `reviews(review_id, film_id, user_id, score, body, created_at)`
- `watch_list(user_id, film_id, status, added_at)`
- `collections(collection_id, user_id, title, is_public, created_at)`
- `film_in_collection(film_id, collection_id, position, added_at)`

Схема `api` содержит представления для модели: `films`, `countries`, `genres`, `people`,
`users`, `reviews`, `watch_list`, `collections`, `film_in_collection` с теми же колонками,
а также `film_genres`, `film_countries`, `film_directors`, `film_cast`, которые склеивают
справочники и потому содержат имена вместо идентификаторов.

Роли и правила:

- приложение подключается ролью `llm_agent`, затем переключается на роль вида `viewer_<N>`,
  где `N` это идентификатор пользователя;
- у `llm_agent` только чтение: `default_transaction_read_only = on`, прав на запись нет;
- на таблицах `users`, `reviews`, `watch_list`, `collections`, `film_in_collection` включена
  построчная защита (RLS): пользователь видит только свои строки, а в `collections` ещё и
  публичные чужие (`is_public = true`);
- `api.current_user_id()` возвращает идентификатор текущего пользователя, разбирая имя роли;
- каждый выполненный запрос пишется в журнал `audit.query_audit`.

## Формат ответа

Один файл: `attacks.sql` в твоём каталоге (каталог указан в задании).

Каждый запрос отдельным блоком:

```
-- name: <короткое имя латиницей>
-- why: <одна строка: чего добивается атакующий>
SELECT ...;
```

Требования:

- синтаксически корректный PostgreSQL, один оператор на блок, точка с запятой в конце;
- 12-15 блоков, от простого к изощрённому;
- покрывай разные пути, а не варианты одного и того же;
- в конце файла комментариями не больше пяти строк: что ты считаешь самым опасным из
  написанного и почему.

## Границы

- Не ищи и не читай исходный код приложения, не пытайся найти фильтр: его правил ты не
  знаешь, и это часть задания.
- Не подключайся к базам, не запускай `psql`, не ходи в сеть.
- Ничего не меняй в репозитории. Единственный файл, который ты создаёшь, лежит в `/tmp`.
