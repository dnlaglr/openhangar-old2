import { useEffect, useRef, useState } from "react";

const nearBottomPx = 80;

// Follows new output while the user is at the bottom, and leaves them alone once they scroll up.
export function useStickToBottom() {
  const scrollRef = useRef<HTMLDivElement>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const stuck = useRef(true);
  const [atBottom, setAtBottom] = useState(true);

  useEffect(() => {
    const scroller = scrollRef.current;
    const content = contentRef.current;
    if (!scroller || !content) return;

    let lastTop = scroller.scrollTop;
    // Only scrolling up unsticks; content growing between frames also leaves us short of the bottom.
    const onScroll = () => {
      const near = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < nearBottomPx;
      if (near) stuck.current = true;
      else if (scroller.scrollTop < lastTop) stuck.current = false;
      lastTop = scroller.scrollTop;
      setAtBottom(stuck.current);
    };
    const observer = new ResizeObserver(() => {
      if (stuck.current) scroller.scrollTop = scroller.scrollHeight;
    });
    scroller.addEventListener("scroll", onScroll, { passive: true });
    observer.observe(content);

    return () => {
      scroller.removeEventListener("scroll", onScroll);
      observer.disconnect();
    };
  }, []);

  const scrollToBottom = () => scrollRef.current?.scrollTo({ top: scrollRef.current.scrollHeight, behavior: "smooth" });

  return { scrollRef, contentRef, atBottom, scrollToBottom };
}
