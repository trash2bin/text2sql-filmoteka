import { useEffect, useState } from "react";
import { getCollections } from "../api";
import type { Collection } from "../api";
import { errorText } from "../format";

interface Props {
  userId: number;
}

export function CollectionsPage({ userId }: Props) {
  const [collections, setCollections] = useState<Collection[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    setError("");
    getCollections(userId)
      .then((loaded) => {
        if (alive) {
          setCollections(loaded);
        }
      })
      .catch((problem: unknown) => {
        if (alive) {
          setCollections(null);
          setError(errorText(problem));
        }
      });
    return () => {
      alive = false;
    };
  }, [userId]);

  return (
    <>
      <h2 className="page-title">коллекции</h2>

      {error !== "" && <p className="error">коллекции недоступны: {error}</p>}
      {error === "" && collections === null && <p className="muted">загружаем коллекции</p>}
      {collections !== null && collections.length === 0 && <p className="muted">коллекций нет</p>}

      {collections !== null &&
        collections.map((collection) => (
          <div key={collection.collection_id} className="collection collection-card">
            <div className="collection-head">
              <span className="collection-title">{collection.title}</span>
              <span className="film-meta">
                {collection.own ? "своя" : `viewer_${collection.user_id}`} ·{" "}
                {collection.is_public ? "публичная" : "приватная"}
              </span>
            </div>
            <p className="collection-films">{collection.films}</p>
          </div>
        ))}
    </>
  );
}
