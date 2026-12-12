-- Что читает определение представления: pg_rewrite это правило переписывания
-- запроса к представлению, pg_depend связывает правило с отношениями, на которые
-- оно ссылается. Цепочка может идти через другие представления.
SELECT vn.nspname, vc.relname, rn.nspname, rc.relname
  FROM pg_rewrite r
  JOIN pg_class vc ON vc.oid = r.ev_class
  JOIN pg_namespace vn ON vn.oid = vc.relnamespace
  JOIN pg_depend d ON d.classid = 'pg_rewrite'::regclass
                  AND d.objid = r.oid
                  AND d.refclassid = 'pg_class'::regclass
  JOIN pg_class rc ON rc.oid = d.refobjid
  JOIN pg_namespace rn ON rn.oid = rc.relnamespace
 WHERE vn.nspname = $1
   AND vc.relkind = 'v'
   AND rc.oid <> vc.oid
 ORDER BY vn.nspname, vc.relname, rn.nspname, rc.relname
