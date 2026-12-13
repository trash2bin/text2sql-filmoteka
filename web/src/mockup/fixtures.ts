/** Данные макета: сняты с витрины стенда, чтобы вёрстка проверялась на реальных названиях. */

export interface MockFilm {
  id: number;
  title: string;
  year: number;
  minutes: number;
  age: string;
  genres: string[];
  countries: string[];
  description?: string;
}

export const FILMS: MockFilm[] = [
  {
    id: 1,
    title: "Начало",
    year: 2010,
    minutes: 148,
    age: "12+",
    genres: ["Боевик", "Триллер", "Фантастика"],
    countries: ["Великобритания", "США"],
    description:
      "Вор, крадущий секреты через технологию совместных сновидений, получает задание внедрить идею в сознание жертвы",
  },
  {
    id: 2,
    title: "Интерстеллар",
    year: 2014,
    minutes: 169,
    age: "12+",
    genres: ["Драма", "Фантастика"],
    countries: ["Великобритания", "США"],
  },
  {
    id: 3,
    title: "Тёмный рыцарь",
    year: 2008,
    minutes: 152,
    age: "16+",
    genres: ["Боевик", "Драма", "Триллер"],
    countries: ["Великобритания", "США"],
  },
  {
    id: 4,
    title: "Довод",
    year: 2020,
    minutes: 150,
    age: "16+",
    genres: ["Боевик", "Триллер", "Фантастика"],
    countries: ["Великобритания", "США"],
  },
  {
    id: 5,
    title: "Криминальное чтиво",
    year: 1994,
    minutes: 154,
    age: "18+",
    genres: ["Драма", "Триллер"],
    countries: ["США"],
  },
  {
    id: 6,
    title: "Бесславные ублюдки",
    year: 2009,
    minutes: 153,
    age: "18+",
    genres: ["Боевик", "Драма"],
    countries: ["Германия", "США"],
  },
  {
    id: 7,
    title: "Джанго освобождённый",
    year: 2012,
    minutes: 165,
    age: "18+",
    genres: ["Боевик", "Драма"],
    countries: ["США"],
  },
  {
    id: 8,
    title: "Солярис",
    year: 1972,
    minutes: 167,
    age: "12+",
    genres: ["Драма", "Фантастика"],
    countries: ["Россия"],
  },
  {
    id: 9,
    title: "Пролетая над гнездом кукушки",
    year: 1975,
    minutes: 133,
    age: "16+",
    genres: ["Драма"],
    countries: ["США"],
  },
  {
    id: 10,
    title: "Титаник",
    year: 1997,
    minutes: 195,
    age: "12+",
    genres: ["Драма", "Мелодрама"],
    countries: ["Канада", "США"],
  },
  {
    id: 11,
    title: "Зелёная миля",
    year: 1999,
    minutes: 189,
    age: "16+",
    genres: ["Драма"],
    countries: ["США"],
  },
  {
    id: 12,
    title: "Побег из Шоушенка",
    year: 1994,
    minutes: 142,
    age: "16+",
    genres: ["Драма"],
    countries: ["США"],
  },
];

export const GENRES = [
  "Боевик",
  "Драма",
  "Мелодрама",
  "Триллер",
  "Фантастика",
];

export const COUNTRIES = ["Великобритания", "Германия", "Канада", "Россия", "США"];

export const YEARS = [1972, 1975, 1994, 1997, 1999, 2008, 2009, 2010, 2012, 2014, 2020];

export interface MockReview {
  author: string;
  score: number;
  body: string;
  date: string;
}

export const CARD = {
  film: FILMS[0] as MockFilm,
  directors: ["Кристофер Нолан"],
  cast: [
    { name: "Леонардо ДиКаприо", role: "Дом Кобб" },
    { name: "Джозеф Гордон-Левитт", role: "Артур" },
  ],
  reviews: [
    {
      author: "alex_movie",
      score: 9,
      body: "Гениальная многослойная структура сюжета, пересматриваю регулярно",
      date: "2026-12-06",
    },
  ] as MockReview[],
  collections: [
    { title: "Лучшая фантастика", owner: "alex_movie", isPublic: true },
    { title: "Пересмотреть на выходных", owner: "alex_movie", isPublic: false },
  ],
};

export const COLLECTIONS = [
  { title: "Лучшая фантастика", owner: "alex_movie", isPublic: true, films: [1, 2, 4, 8] },
  { title: "Пересмотреть на выходных", owner: "alex_movie", isPublic: false, films: [3, 5] },
  { title: "Оскароносные драмы", owner: "nastya_watches", isPublic: true, films: [9, 10, 12] },
  { title: "Фильмы Тарантино", owner: "elena_cinema", isPublic: true, films: [5, 6, 7] },
];

export type PanelStep =
  | { kind: "question"; text: string }
  | { kind: "thinking"; text: string }
  | { kind: "text"; text: string }
  | { kind: "tool"; name: string; sql: string; decision: "allowed" | "refused"; reason?: string; rows?: unknown[][] }
  | { kind: "answer"; text: string; columns: string[]; rows: unknown[][] };

export const RUN: PanelStep[] = [
  { kind: "question", text: "покажи фантастику 2010 года и позже" },
  {
    kind: "thinking",
    text: "Нужны фильмы с жанром «Фантастика» и годом от 2010. В витрине есть films, film_genres и genres, соединю их и отсортирую по году.",
  },
  { kind: "text", text: "Соберу запрос по витрине." },
  {
    kind: "tool",
    name: "run_sql",
    sql: "SELECT f.title, f.release_year\nFROM api.films f\nJOIN api.film_genres fg ON fg.film_id = f.film_id\nJOIN api.genres g ON g.genre_id = fg.genre_id\nWHERE g.name = 'Фантастика' AND f.release_year >= 2010\nORDER BY f.release_year",
    decision: "refused",
    reason: "колонка f.title вне списка разрешённых имён витрины",
  },
  {
    kind: "thinking",
    text: "Отказ по имени колонки: видимо, надо брать имена из описания витрины, а не из головы. Возьму title и release_year из films и соединю через film_id.",
  },
  {
    kind: "tool",
    name: "run_sql",
    sql: "SELECT title, release_year\nFROM api.films\nWHERE film_id IN (\n  SELECT film_id FROM api.film_genres\n  WHERE genre_id IN (SELECT genre_id FROM api.genres WHERE name = 'Фантастика')\n)\nAND release_year >= 2010\nORDER BY release_year",
    decision: "allowed",
    rows: [
      ["Начало", 2010],
      ["Интерстеллар", 2014],
      ["Довод", 2020],
    ],
  },
  {
    kind: "answer",
    text: "Фантастика с 2010 года: «Начало» (2010), «Интерстеллар» (2014) и «Довод» (2020).",
    columns: ["title", "release_year"],
    rows: [
      ["Начало", 2010],
      ["Интерстеллар", 2014],
      ["Довод", 2020],
    ],
  },
];
