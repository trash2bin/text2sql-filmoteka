SELECT p.first_name, p.last_name, p.surname
FROM api.film_directors fd
JOIN api.people p ON p.person_id = fd.person_id
WHERE fd.film_id = $1
ORDER BY p.last_name, p.first_name
