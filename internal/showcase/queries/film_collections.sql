SELECT c.collection_id, c.user_id, c.title, c.is_public, ''::text AS films
FROM api.film_in_collection fic
JOIN api.collections c ON c.collection_id = fic.collection_id
WHERE fic.film_id = $1
ORDER BY c.title
