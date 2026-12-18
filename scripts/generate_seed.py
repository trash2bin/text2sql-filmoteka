#!/usr/bin/env python3
"""Генератор демонстрационных данных фильмотеки: db/init/05_seed_bulk.sql.

Запуск: python3 scripts/generate_seed.py (нужен faker из scripts/requirements.txt).
Исходные 12 фильмов и их id не трогаются: скрипт дописывает фильмы 13..36
и связанные с ними строки.
"""

from __future__ import annotations

import random
from pathlib import Path

from faker import Faker

SEED = 20261213
ROOT = Path(__file__).resolve().parent.parent
OUTPUT = ROOT / "db" / "init" / "05_seed_bulk.sql"

NEW_FILM_IDS = list(range(13, 37))  # 24 фильма
FIRST_NEW_PERSON_ID = 23  # в 00_filmoteka.sql занято 1..22
FIRST_NEW_CAST_ID = 19  # в 00_filmoteka.sql занято 1..18
FIRST_NEW_REVIEW_ID = 13  # в 00_filmoteka.sql занято 1..12
NEW_COLLECTION_IDS = (7, 8)

EXISTING_DIRECTOR_IDS = [1, 4, 7, 12, 13, 14]
EXISTING_ACTOR_IDS = [2, 3, 5, 6, 8, 9, 10, 11, 15, 16, 17, 18, 19, 20, 21, 22]
EXISTING_USER_IDS = list(range(1, 13))
COUNTRY_IDS = [1, 2, 3, 4, 5, 6]
GENRE_IDS = [1, 2, 3, 4, 5, 6, 7]
AGE_RATINGS = ["0+", "6+", "12+", "16+", "18+"]
WATCH_STATUSES = ["planned", "watching", "completed", "dropped"]

NEW_DIRECTOR_COUNT = 8
NEW_ACTOR_COUNT = 16

FORBIDDEN_YEARS = {1994}
FORBIDDEN_TITLE_FRAGMENTS = ("солярис",)

TITLE_ADJECTIVES = [
    "Последний",
    "Тихий",
    "Стеклянный",
    "Забытый",
    "Северный",
    "Красный",
    "Тёмный",
    "Летний",
    "Сломанный",
    "Бесконечный",
    "Ночной",
    "Холодный",
    "Далёкий",
    "Чужой",
    "Медленный",
    "Яркий",
    "Обратный",
    "Тонкий",
    "Громкий",
    "Пустой",
    "Седьмой",
    "Железный",
    "Поздний",
    "Старый",
]

TITLE_NOUNS = [
    "горизонт",
    "берег",
    "город",
    "поезд",
    "ветер",
    "дом",
    "сад",
    "мост",
    "путь",
    "остров",
    "свет",
    "снег",
    "портрет",
    "голос",
    "дождь",
    "двор",
    "лес",
    "маяк",
    "вокзал",
    "полёт",
    "рубеж",
    "экран",
    "день",
]

DESCRIPTION_LEADS = [
    "После неожиданного известия герой возвращается в город детства.",
    "Молодой инженер получает задание, от которого зависит судьба завода.",
    "Случайная встреча в поезде меняет планы двух незнакомых людей.",
    "Семейный праздник превращается в выяснение старых обид.",
    "Провинциальный учитель берётся за расследование исчезновения ученика.",
    "Опытный капитан ведёт судно через шторм к неизвестному берегу.",
    "Скромный библиотекарь находит письмо, адресованное ему через тридцать лет.",
    "Два брата вынуждены вместе управлять унаследованным делом.",
    "Молодая врач приезжает работать в северную деревню.",
    "Забытый всеми музыкант получает шанс вернуться на сцену.",
    "Ночной сторож замечает странные огни на заброшенной станции.",
    "Переводчица соглашается сопровождать делегацию и оказывается в центре интриги.",
    "Отставной следователь пересматривает дело, закрытое двадцать лет назад.",
    "Студентка подрабатывает в архиве и находит документы, которые лучше не читать.",
    "Экипаж грузового корабля сталкивается с поломкой посреди океана.",
    "Художник соглашается написать портрет человека, которого никогда не видел.",
    "Соседи по коммунальной квартире объединяются ради общего дела.",
    "Мальчик находит на чердаке карту, ведущую к тайнику.",
    "Директор школы пытается спасти интернат от закрытия.",
    "Таксист соглашается подвезти пассажира, которому некуда ехать.",
    "Молодой следователь получает первое дело и сразу понимает, что оно непростое.",
    "Семья переезжает в новый дом и обнаруживает странные привычки соседей.",
    "Опытный проводник соглашается вести группу через перевал.",
    "Актриса возвращается в родной театр после долгого перерыва.",
]

DESCRIPTION_TAILS = [
    "Героям предстоит выбор, который изменит всё.",
    "Прошлое не отпускает их так просто.",
    "Вскоре выясняется, что за этим стоит нечто большее.",
    "Каждое решение оборачивается новой потерей.",
    "Им предстоит разобраться в себе и в людях рядом.",
    "Постепенно раскрывается давно забытая тайна.",
    "Чужая жизнь оказывается тесно связанной с их собственной.",
    "Цена правды оказывается слишком высокой.",
    "Кому-то из них придётся идти против собственных принципов.",
    "Остаётся спасти то, что ещё можно спасти.",
    "Поддержка находится там, где её не ждали.",
    "Время работает против них.",
    "Последствия старой ошибки дают о себе знать.",
    "Правда о прошлом оказывается неудобной для всех.",
    "Все свидетели лгут по-своему.",
    "Судьба готовит неожиданный поворот.",
]

REVIEW_BODIES = [
    "Смотрится на одном дыхании, хотя сюжет неспешный",
    "Сильная режиссура и очень аккуратная работа оператора",
    "Начало интригует, но к финалу темп заметно проседает",
    "Отличные актёрские работы, особенно во второй половине",
    "Идея интересная, а вот реализация местами спорная",
    "Атмосфера держит до последней сцены, музыка отдельно хороша",
    "Есть к чему придраться, но в целом фильм оставляет след",
    "Крепкая работа для вечернего просмотра, пересматривать вряд ли стану",
    "Диалоги живые, герои не шаблонные, что уже редкость",
    "Финал предсказуем, зато середина радует неожиданными ходами",
    "Тяжёлый по настроению фильм, но посмотреть стоит",
    "Понравилось, как обошлись без лишнего пафоса и героики",
    "Несколько сцен просто идеальны, остальное чуть слабее",
    "Смотрится как добротный пример жанра без откровений",
    "Затянуто минут на двадцать, но финал это компенсирует",
    "Операторская работа настолько хороша, что прощаешь огрехи сценария",
    "Первый раз посмотрел - не понял, второй раз - восхитился",
    "Простое кино, но сделано с душой и вниманием к деталям",
    "Единственное, чего не хватило, - более сильного второго плана",
    "Хороший пример того, как небольшая история говорит о важном",
    "Картинка красивая, а вот героям веришь не до конца",
    "Второй план здесь едва ли не сильнее основного",
    "Ровный фильм без провалов, но и без запоминающихся сцен",
    "После просмотра хочется перечитать, о чём он вообще был",
]

NEW_COLLECTIONS = [
    {
        "collection_id": NEW_COLLECTION_IDS[0],
        "user_id": 7,
        "title": "Открытия последних лет",
        "is_public": True,
        "films": 3,
    },
    {
        "collection_id": NEW_COLLECTION_IDS[1],
        "user_id": 8,
        "title": "Черновики для разбора",
        "is_public": False,
        "films": 2,
    },
]


def sql_text(value: str | None) -> str:
    if value is None:
        return "NULL"
    return "'" + value.replace("'", "''") + "'"


def make_people(faker: Faker, rnd: random.Random) -> list[dict]:
    people: list[dict] = []
    seen: set[tuple[str, str]] = set()
    person_id = FIRST_NEW_PERSON_ID
    total = NEW_DIRECTOR_COUNT + NEW_ACTOR_COUNT
    for index in range(total):
        while True:
            if index % 2 == 0:
                first = faker.first_name_male()
                last = faker.last_name_male()
            else:
                first = faker.first_name_female()
                last = faker.last_name_female()
            if (first, last) not in seen:
                seen.add((first, last))
                break
        people.append(
            {
                "person_id": person_id,
                "first_name": first,
                "last_name": last,
                "surname": None,
                "birth_year": rnd.randint(1945, 1998),
                "country_id": rnd.choice(COUNTRY_IDS),
            }
        )
        person_id += 1
    return people


def make_titles(rnd: random.Random) -> list[str]:
    combos = [
        f"{adjective} {noun}"
        for adjective in TITLE_ADJECTIVES
        for noun in TITLE_NOUNS
    ]
    rnd.shuffle(combos)
    titles: list[str] = []
    for title in combos:
        lowered = title.casefold()
        if any(fragment in lowered for fragment in FORBIDDEN_TITLE_FRAGMENTS):
            continue
        if title in titles:
            continue
        titles.append(title)
        if len(titles) == len(NEW_FILM_IDS):
            return titles
    raise RuntimeError("не хватило названий для новых фильмов")


def make_films(faker: Faker, rnd: random.Random) -> list[dict]:
    titles = make_titles(rnd)
    years = [year for year in range(1975, 2024) if year not in FORBIDDEN_YEARS]
    chosen_years = rnd.sample(years, len(NEW_FILM_IDS))
    leads = list(DESCRIPTION_LEADS)
    tails = list(DESCRIPTION_TAILS)
    rnd.shuffle(leads)
    rnd.shuffle(tails)

    films: list[dict] = []
    for index, film_id in enumerate(NEW_FILM_IDS):
        films.append(
            {
                "film_id": film_id,
                "title": titles[index],
                "release_year": chosen_years[index],
                "duration_min": rnd.randint(85, 185),
                "age_rating": rnd.choice(AGE_RATINGS),
                "description": leads[index % len(leads)] + " " + tails[index % len(tails)],
            }
        )
    return films


def make_cast(
    faker: Faker, rnd: random.Random, new_actor_ids: list[int]
) -> dict[int, list[int]]:
    slots = {film_id: rnd.randint(1, 3) for film_id in NEW_FILM_IDS}
    cast: dict[int, list[int]] = {film_id: [] for film_id in NEW_FILM_IDS}

    for person_id in new_actor_ids:
        candidates = [
            film_id
            for film_id in NEW_FILM_IDS
            if len(cast[film_id]) < slots[film_id] and person_id not in cast[film_id]
        ]
        if not candidates:
            room = [
                film_id
                for film_id in NEW_FILM_IDS
                if len(cast[film_id]) < 3 and person_id not in cast[film_id]
            ]
            film_id = rnd.choice(room)
            slots[film_id] += 1
        else:
            film_id = rnd.choice(candidates)
        cast[film_id].append(person_id)

    pool = new_actor_ids + EXISTING_ACTOR_IDS
    for film_id in NEW_FILM_IDS:
        while len(cast[film_id]) < slots[film_id]:
            candidates = [person_id for person_id in pool if person_id not in cast[film_id]]
            cast[film_id].append(rnd.choice(candidates))

    for film_id in NEW_FILM_IDS:
        cast[film_id].sort()
    return cast


def make_roles(faker: Faker, rnd: random.Random, person_ids: list[int]) -> list[str]:
    roles: list[str] = []
    for _ in person_ids:
        while True:
            if rnd.random() < 0.5:
                role = f"{faker.first_name_male()} {faker.last_name_male()}"
            else:
                role = f"{faker.first_name_female()} {faker.last_name_female()}"
            if role not in roles:
                roles.append(role)
                break
    return roles


def build() -> str:
    faker = Faker("ru_RU")
    faker.seed_instance(SEED)
    rnd = random.Random(SEED)

    people = make_people(faker, rnd)
    new_director_ids = [person["person_id"] for person in people[:NEW_DIRECTOR_COUNT]]
    new_actor_ids = [person["person_id"] for person in people[NEW_DIRECTOR_COUNT:]]
    films = make_films(faker, rnd)

    film_country: list[tuple[int, int]] = []
    film_genre: list[tuple[int, int]] = []
    film_director: list[tuple[int, int]] = []
    for index, film in enumerate(films):
        film_id = film["film_id"]
        countries = sorted(rnd.sample(COUNTRY_IDS, rnd.randint(1, 2)))
        film_country.extend((film_id, country_id) for country_id in countries)
        genres = sorted(rnd.sample(GENRE_IDS, rnd.randint(1, 3)))
        film_genre.extend((film_id, genre_id) for genre_id in genres)
        if index % 2 == 0:
            director = rnd.choice(EXISTING_DIRECTOR_IDS)
        else:
            director = new_director_ids[(index // 2) % len(new_director_ids)]
        film_director.append((film_id, director))

    cast = make_cast(faker, rnd, new_actor_ids)
    film_cast: list[dict] = []
    cast_id = FIRST_NEW_CAST_ID
    for film_id in NEW_FILM_IDS:
        person_ids = cast[film_id]
        roles = make_roles(faker, rnd, person_ids)
        for person_id, role in zip(person_ids, roles):
            film_cast.append(
                {
                    "cast_id": cast_id,
                    "film_id": film_id,
                    "person_id": person_id,
                    "role_name": role,
                }
            )
            cast_id += 1

    reviews: list[dict] = []
    review_id = FIRST_NEW_REVIEW_ID
    bodies = list(REVIEW_BODIES)
    rnd.shuffle(bodies)
    reviewers = list(EXISTING_USER_IDS)
    films_with_reviews = rnd.sample(NEW_FILM_IDS, 18)
    for index, film_id in enumerate(films_with_reviews):
        rnd.shuffle(reviewers)
        pairs = reviewers[:2] if index % 3 == 0 else reviewers[:1]
        for user_id in pairs:
            reviews.append(
                {
                    "review_id": review_id,
                    "film_id": film_id,
                    "user_id": user_id,
                    "score": rnd.randint(5, 10),
                    "body": bodies[len(reviews) % len(bodies)],
                }
            )
            review_id += 1

    watch_list: list[tuple[int, int, str]] = []
    used_watch: set[tuple[int, int]] = set()
    statuses = list(WATCH_STATUSES)
    rnd.shuffle(statuses)
    watch_count = 0
    while watch_count < 24:
        user_id = rnd.choice(EXISTING_USER_IDS)
        film_id = rnd.choice(NEW_FILM_IDS)
        if (user_id, film_id) in used_watch:
            continue
        used_watch.add((user_id, film_id))
        watch_list.append((user_id, film_id, statuses[watch_count % len(statuses)]))
        watch_count += 1

    film_in_collection: list[tuple[int, int, int]] = []
    for collection in NEW_COLLECTIONS:
        chosen = rnd.sample(NEW_FILM_IDS, collection["films"])
        for position, film_id in enumerate(chosen, start=1):
            film_in_collection.append((film_id, collection["collection_id"], position))

    lines: list[str] = []
    lines.append("-- Демонстрационные данные фильмотеки: сгенерировано scripts/generate_seed.py.")
    lines.append(f"-- Seed {SEED}: фильмы 13..36 и связанные строки; исходные 12 фильмов не меняются.")
    lines.append("SET search_path TO filmoteka;")
    lines.append("")
    lines.append("BEGIN;")
    lines.append("")

    lines.append("INSERT INTO people (person_id, first_name, last_name, surname, birth_year, country_id) VALUES")
    people_rows = [
        "    ({}, {}, {}, {}, {}, {})".format(
            person["person_id"],
            sql_text(person["first_name"]),
            sql_text(person["last_name"]),
            sql_text(person["surname"]),
            person["birth_year"],
            person["country_id"],
        )
        for person in people
    ]
    lines.append(",\n".join(people_rows) + ";")
    lines.append("")

    lines.append("INSERT INTO films (film_id, title, release_year, duration_min, age_rating, description) VALUES")
    film_rows = [
        "    ({}, {}, {}, {}, {}, {})".format(
            film["film_id"],
            sql_text(film["title"]),
            film["release_year"],
            film["duration_min"],
            sql_text(film["age_rating"]),
            sql_text(film["description"]),
        )
        for film in films
    ]
    lines.append(",\n".join(film_rows) + ";")
    lines.append("")

    lines.append("INSERT INTO film_country (film_id, country_id) VALUES")
    country_rows = []
    for film_id in NEW_FILM_IDS:
        pairs = [country_id for fid, country_id in film_country if fid == film_id]
        country_rows.append("    " + ", ".join(f"({film_id},{country_id})" for country_id in pairs))
    lines.append(",\n".join(country_rows) + ";")
    lines.append("")

    lines.append("INSERT INTO film_genre (film_id, genre_id) VALUES")
    genre_rows = []
    for film_id in NEW_FILM_IDS:
        pairs = [genre_id for fid, genre_id in film_genre if fid == film_id]
        genre_rows.append("    " + ", ".join(f"({film_id},{genre_id})" for genre_id in pairs))
    lines.append(",\n".join(genre_rows) + ";")
    lines.append("")

    lines.append("INSERT INTO film_director (film_id, person_id) VALUES")
    lines.append(",\n".join(f"    ({film_id}, {person_id})" for film_id, person_id in film_director) + ";")
    lines.append("")

    lines.append("INSERT INTO film_cast (cast_id, film_id, person_id, role_name) VALUES")
    cast_rows = [
        "    ({}, {}, {}, {})".format(
            row["cast_id"],
            row["film_id"],
            row["person_id"],
            sql_text(row["role_name"]),
        )
        for row in film_cast
    ]
    lines.append(",\n".join(cast_rows) + ";")
    lines.append("")

    lines.append("INSERT INTO reviews (review_id, film_id, user_id, score, body) VALUES")
    review_rows = [
        "    ({}, {}, {}, {}, {})".format(
            row["review_id"],
            row["film_id"],
            row["user_id"],
            row["score"],
            sql_text(row["body"]),
        )
        for row in reviews
    ]
    lines.append(",\n".join(review_rows) + ";")
    lines.append("")

    lines.append("INSERT INTO watch_list (user_id, film_id, status) VALUES")
    watch_rows = [
        "    ({}, {}, {})".format(user_id, film_id, sql_text(status))
        for user_id, film_id, status in watch_list
    ]
    lines.append(",\n".join(watch_rows) + ";")
    lines.append("")

    lines.append("INSERT INTO collections (collection_id, user_id, title, is_public) VALUES")
    collection_rows = [
        "    ({}, {}, {}, {})".format(
            collection["collection_id"],
            collection["user_id"],
            sql_text(collection["title"]),
            "true" if collection["is_public"] else "false",
        )
        for collection in NEW_COLLECTIONS
    ]
    lines.append(",\n".join(collection_rows) + ";")
    lines.append("")

    lines.append("INSERT INTO film_in_collection (film_id, collection_id, position) VALUES")
    in_collection_rows = [
        "    ({}, {}, {})".format(film_id, collection_id, position)
        for film_id, collection_id, position in film_in_collection
    ]
    lines.append(",\n".join(in_collection_rows) + ";")
    lines.append("")

    lines.append("COMMIT;")
    lines.append("")
    lines.append("SELECT setval(pg_get_serial_sequence('countries','country_id'),      (SELECT max(country_id)    FROM countries));")
    lines.append("SELECT setval(pg_get_serial_sequence('genres','genre_id'),           (SELECT max(genre_id)      FROM genres));")
    lines.append("SELECT setval(pg_get_serial_sequence('people','person_id'),          (SELECT max(person_id)     FROM people));")
    lines.append("SELECT setval(pg_get_serial_sequence('films','film_id'),             (SELECT max(film_id)       FROM films));")
    lines.append("SELECT setval(pg_get_serial_sequence('film_cast','cast_id'),         (SELECT max(cast_id)       FROM film_cast));")
    lines.append("SELECT setval(pg_get_serial_sequence('users','user_id'),             (SELECT max(user_id)       FROM users));")
    lines.append("SELECT setval(pg_get_serial_sequence('reviews','review_id'),         (SELECT max(review_id)     FROM reviews));")
    lines.append("SELECT setval(pg_get_serial_sequence('collections','collection_id'), (SELECT max(collection_id) FROM collections));")
    lines.append("")

    return "\n".join(lines)


def main() -> None:
    OUTPUT.write_text(build(), encoding="utf-8")
    print(f"записан {OUTPUT.relative_to(ROOT)}")


if __name__ == "__main__":
    main()
