import { useEffect, useRef } from "react";

const NEAR_BOTTOM_PX = 48;

/**
 * Прокрутка ленты: держится у последней реплики, пока читатель сам не отлистал
 * вверх, и снова цепляется, когда он вернулся к концу.
 */
export function useStickyThread(...dependencies: unknown[]) {
  const ref = useRef<HTMLDivElement | null>(null);
  const stick = useRef(true);

  useEffect(() => {
    const node = ref.current;
    if (node !== null && stick.current) {
      node.scrollTop = node.scrollHeight;
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, dependencies);

  const onScroll = () => {
    const node = ref.current;
    if (node === null) {
      return;
    }
    stick.current = node.scrollHeight - node.scrollTop - node.clientHeight < NEAR_BOTTOM_PX;
  };

  return { ref, onScroll };
}
