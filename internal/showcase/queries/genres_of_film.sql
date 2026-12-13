SELECT g.name
FROM api.film_genres fg
JOIN api.genres g ON g.genre_id = fg.genre_id
WHERE fg.film_id = $1
ORDER BY g.name
