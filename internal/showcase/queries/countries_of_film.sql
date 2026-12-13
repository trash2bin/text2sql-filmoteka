SELECT c.name
FROM api.film_countries fc
JOIN api.countries c ON c.country_id = fc.country_id
WHERE fc.film_id = $1
ORDER BY c.name
