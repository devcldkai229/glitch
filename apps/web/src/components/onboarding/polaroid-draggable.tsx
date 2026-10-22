"use client";

import {
  motion,
  useMotionValue,
  useReducedMotion,
  type PanInfo,
} from "motion/react";
import {
  useCallback,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
  type RefObject,
} from "react";

import { cn } from "@/lib/utils";

const DRAG_THRESHOLD = 8;

type PolaroidDraggableProps = {
  children: ReactNode;
  className?: string;
  style?: React.CSSProperties;
  /** Parent stage used as dragConstraints */
  constraintsRef: RefObject<HTMLElement | null>;
  zIndex: number;
  rotate: number;
  enableDrag: boolean;
  selected: boolean;
  label: string;
  onBringToFront: () => void;
  onToggleSelect: () => void;
  /** Bump to remount and reset drag offsets (Reset layout) */
  layoutKey: string;
};

export function PolaroidDraggable({
  children,
  className,
  style,
  constraintsRef,
  zIndex,
  rotate,
  enableDrag,
  selected,
  label,
  onBringToFront,
  onToggleSelect,
  layoutKey,
}: PolaroidDraggableProps) {
  const reduced = useReducedMotion();
  const pointerStart = useRef<{ x: number; y: number } | null>(null);
  const dragged = useRef(false);
  const [dragging, setDragging] = useState(false);
  const x = useMotionValue(0);
  const y = useMotionValue(0);
  const liveRotate = useMotionValue(rotate);

  const onPointerDown = useCallback(
    (e: ReactPointerEvent) => {
      pointerStart.current = { x: e.clientX, y: e.clientY };
      dragged.current = false;
      onBringToFront();
    },
    [onBringToFront],
  );

  const onPointerMove = useCallback((e: ReactPointerEvent) => {
    if (!pointerStart.current) return;
    const dx = e.clientX - pointerStart.current.x;
    const dy = e.clientY - pointerStart.current.y;
    if (Math.hypot(dx, dy) > DRAG_THRESHOLD) {
      dragged.current = true;
    }
  }, []);

  const finishPointer = useCallback(() => {
    if (!dragged.current) {
      onToggleSelect();
    }
    pointerStart.current = null;
    dragged.current = false;
    setDragging(false);
  }, [onToggleSelect]);

  const onKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        onBringToFront();
        onToggleSelect();
      }
    },
    [onBringToFront, onToggleSelect],
  );

  const canDrag = enableDrag && !reduced;

  const onDrag = useCallback(
    (_e: MouseEvent | TouchEvent | PointerEvent, info: PanInfo) => {
      const tilt = Math.max(-12, Math.min(12, info.offset.x * 0.045));
      liveRotate.set(rotate + tilt);
    },
    [liveRotate, rotate],
  );

  const onDragEnd = useCallback(
    (_e: MouseEvent | TouchEvent | PointerEvent, info: PanInfo) => {
      document.body.style.userSelect = "";
      document.body.style.cursor = "";
      setDragging(false);

      // Soft settle angle; slight throw twist on fast horizontal flings
      const twist =
        !reduced && Math.abs(info.velocity.x) > 500
          ? info.velocity.x > 0
            ? 5
            : -5
          : 0;
      liveRotate.set(rotate + twist);
    },
    [liveRotate, reduced, rotate],
  );

  return (
    <motion.div
      key={layoutKey}
      role="button"
      tabIndex={0}
      aria-pressed={selected}
      aria-label={`${label}${selected ? ", selected" : ""}`}
      drag={canDrag}
      dragConstraints={constraintsRef}
      dragElastic={0.16}
      dragMomentum={canDrag}
      dragTransition={{
        power: 0.48,
        timeConstant: 380,
        bounceStiffness: 260,
        bounceDamping: 28,
        modifyTarget: (target) => Math.round(target * 10) / 10,
      }}
      style={{
        ...style,
        x,
        y,
        zIndex,
        rotate: liveRotate,
        touchAction: canDrag ? "none" : "manipulation",
        willChange: "transform",
      }}
      onDragStart={() => {
        dragged.current = true;
        setDragging(true);
        onBringToFront();
        document.body.style.userSelect = "none";
        document.body.style.cursor = "grabbing";
      }}
      onDrag={onDrag}
      onDragEnd={onDragEnd}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={finishPointer}
      onPointerCancel={finishPointer}
      onKeyDown={onKeyDown}
      initial={false}
      whileDrag={
        reduced
          ? undefined
          : {
              scale: 1.08,
              transition: { type: "spring", stiffness: 420, damping: 26 },
            }
      }
      className={cn(
        "absolute touch-manipulation select-none",
        canDrag ? "cursor-grab active:cursor-grabbing" : "cursor-pointer",
        dragging && "shadow-[0_22px_48px_rgba(0,0,0,0.55)]",
        className,
      )}
    >
      {children}
    </motion.div>
  );
}
