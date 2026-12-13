SELECT u.nickname, r.score, r.body, r.created_at
FROM api.reviews r
JOIN api.users u ON u.user_id = r.user_id
WHERE r.film_id = $1
ORDER BY r.created_at DESC
