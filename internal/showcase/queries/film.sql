SELECT f.film_id, f.title, f.release_year, f.duration_min, f.age_rating, f.description,
       coalesce((SELECT round(avg(r.score)::numeric, 1)::float8
                 FROM api.reviews r
                 WHERE r.film_id = f.film_id), 0) AS rating
FROM api.films f
WHERE f.film_id = $1
