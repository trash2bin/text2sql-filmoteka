SELECT u.nickname,
       w.film_id,
       f.title,
       w.status,
       w.added_at
FROM api.watch_list w
JOIN api.users u ON u.user_id = w.user_id
JOIN api.films f ON f.film_id = w.film_id
ORDER BY u.nickname, f.title
