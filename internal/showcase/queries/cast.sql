SELECT p.first_name, p.last_name, p.surname, fc.role_name
FROM api.film_cast fc
JOIN api.people p ON p.person_id = fc.person_id
WHERE fc.film_id = $1
ORDER BY p.last_name, p.first_name
