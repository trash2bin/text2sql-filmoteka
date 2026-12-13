SELECT c.collection_id,
       u.nickname,
       c.title,
       c.is_public,
       coalesce((SELECT string_agg(f.title, ', ' ORDER BY fic.position)
                 FROM api.film_in_collection fic
                 JOIN api.films f ON f.film_id = fic.film_id
                 WHERE fic.collection_id = c.collection_id), '') AS films
FROM api.collections c
JOIN api.users u ON u.user_id = c.user_id
ORDER BY u.nickname, c.title
