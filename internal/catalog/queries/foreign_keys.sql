-- Внешние ключи по колонкам: conkey/confkey это пары номеров колонок, поэтому
-- unnest разворачивает связь в строки «откуда колонка → куда колонка».
SELECT sn.nspname, sc.relname, sa.attname,
       tn.nspname, tc.relname, ta.attname
  FROM pg_constraint con
  JOIN pg_class sc ON sc.oid = con.conrelid
  JOIN pg_namespace sn ON sn.oid = sc.relnamespace
  JOIN pg_class tc ON tc.oid = con.confrelid
  JOIN pg_namespace tn ON tn.oid = tc.relnamespace
  JOIN LATERAL unnest(con.conkey, con.confkey) AS pair(source, target) ON true
  JOIN pg_attribute sa ON sa.attrelid = sc.oid AND sa.attnum = pair.source
  JOIN pg_attribute ta ON ta.attrelid = tc.oid AND ta.attnum = pair.target
 WHERE con.contype = 'f'
   AND sn.nspname NOT IN ('pg_catalog', 'information_schema')
   AND sn.nspname NOT LIKE 'pg\_%'
 ORDER BY sn.nspname, sc.relname, con.conname
