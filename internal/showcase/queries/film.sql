SELECT film_id, title, release_year, duration_min, age_rating, description
FROM api.films
WHERE film_id = $1
