SELECT f.film_id,
       f.title,
       f.release_year,
       f.duration_min,
       f.age_rating,
       coalesce((SELECT string_agg(g.name, ', ' ORDER BY g.name)
                 FROM api.film_genres fg
                 JOIN api.genres g ON g.genre_id = fg.genre_id
                 WHERE fg.film_id = f.film_id), '') AS genres,
       coalesce((SELECT string_agg(c.name, ', ' ORDER BY c.name)
                 FROM api.film_countries fc
                 JOIN api.countries c ON c.country_id = fc.country_id
                 WHERE fc.film_id = f.film_id), '') AS countries,
       coalesce((SELECT round(avg(r.score)::numeric, 1)::float8
                 FROM api.reviews r
                 WHERE r.film_id = f.film_id), 0) AS rating
FROM api.films f
WHERE ($1::text = '' OR EXISTS (SELECT 1
                                FROM api.film_genres fg
                                JOIN api.genres g ON g.genre_id = fg.genre_id
                                WHERE fg.film_id = f.film_id AND g.name = $1))
  AND ($2::text = '' OR EXISTS (SELECT 1
                                FROM api.film_countries fc
                                JOIN api.countries c ON c.country_id = fc.country_id
                                WHERE fc.film_id = f.film_id AND c.name = $2))
  AND ($3::integer = 0 OR f.release_year = $3)
  AND ($4::text = '' OR f.title ILIKE '%' || $4 || '%')
ORDER BY f.release_year DESC, f.title
