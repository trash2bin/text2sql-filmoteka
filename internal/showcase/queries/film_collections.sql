SELECT c.collection_id, u.nickname, c.title, c.is_public, ''::text AS films
FROM api.film_in_collection fic
JOIN api.collections c ON c.collection_id = fic.collection_id
JOIN api.users u ON u.user_id = c.user_id
WHERE fic.film_id = $1
ORDER BY c.title
