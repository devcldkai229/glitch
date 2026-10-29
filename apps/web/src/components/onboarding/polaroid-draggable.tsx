"use client";

import {
  motion,
  useMotionValue,
  useReducedMotion,
  useSpring,
  useTransform,
  type PanInfo,
} from "motion/react";
import {
  useCallback,
  useEffect,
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
  constraintsRef: RefObject<HTMLElement | null>;
  zIndex: number;
  rotate: number;
  leftPct: number;
  topPct: number;
  enableDrag: boolean;
  selected: boolean;
  label: string;
  onBringToFront: () => void;
  onToggleSelect: () => void;
  /** Bump when shuffle replaces the pile — resets drag offsets */
  shuffleEpoch: number;
};

export function PolaroidDraggable({
  children,
  className,
  style,
  constraintsRef,
  zIndex,
  rotate,
  leftPct,
  topPct,
  enableDrag,
  selected,
  label,
  onBringToFront,
  onToggleSelect,
  shuffleEpoch,
}: PolaroidDraggableProps) {
  const reduced = useReducedMotion();
  const cardRef = useRef<HTMLDivElement>(null);
  const pointerStart = useRef<{ x: number; y: number } | null>(null);
  const dragged = useRef(false);
  const [dragging, setDragging] = useState(false);
  const [hovered, setHovered] = useState(false);

  const x = useMotionValue(0);
  const y = useMotionValue(0);
  const liveRotate = useMotionValue(rotate);
  const mouseX = useMotionValue(0);
  const mouseY = useMotionValue(0);

  const springConfig = { stiffness: 140, damping: 18, mass: 0.45 };

  const rotateX = useSpring(
    useTransform(mouseY, [-180, 180], [8, -8]),
    springConfig,
  );
  const rotateY = useSpring(
    useTransform(mouseX, [-180, 180], [-10, 10]),
    springConfig,
  );
  const glareOpacity = useSpring(
    useTransform(mouseX, [-180, 0, 180], [0.14, 0, 0.14]),
    springConfig,
  );

  useEffect(() => {
    liveRotate.set(rotate);
  }, [liveRotate, rotate]);

  useEffect(() => {
    x.set(0);
    y.set(0);
    liveRotate.set(rotate);
  }, [shuffleEpoch, x, y, liveRotate, rotate]);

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
  const usePerspective = canDrag && !dragging;

  const handleMouseMove = useCallback(
    (e: React.MouseEvent<HTMLDivElement>) => {
      if (!usePerspective || !cardRef.current) return;
      const rect = cardRef.current.getBoundingClientRect();
      mouseX.set(e.clientX - (rect.left + rect.width / 2));
      mouseY.set(e.clientY - (rect.top + rect.height / 2));
    },
    [mouseX, mouseY, usePerspective],
  );

  const handleMouseLeave = useCallback(() => {
    mouseX.set(0);
    mouseY.set(0);
    setHovered(false);
  }, [mouseX, mouseY]);

  const onDrag = useCallback(
    (_e: MouseEvent | TouchEvent | PointerEvent, info: PanInfo) => {
      const tilt = Math.max(-14, Math.min(14, info.offset.x * 0.05));
      liveRotate.set(rotate + tilt);
    },
    [liveRotate, rotate],
  );

  const onDragEnd = useCallback(
    (_e: MouseEvent | TouchEvent | PointerEvent, info: PanInfo) => {
      document.body.style.userSelect = "";
      document.body.style.cursor = "";
      setDragging(false);
      mouseX.set(0);
      mouseY.set(0);

      const twist =
        !reduced && Math.abs(info.velocity.x) > 480
          ? info.velocity.x > 0
            ? 6
            : -6
          : 0;
      liveRotate.set(rotate + twist);
    },
    [liveRotate, mouseX, mouseY, reduced, rotate],
  );

  return (
    <motion.div
      ref={cardRef}
      role="button"
      tabIndex={0}
      aria-pressed={selected}
      aria-label={`${label}${selected ? ", selected" : ""}`}
      drag={canDrag}
      dragConstraints={constraintsRef}
      dragElastic={0.14}
      dragMomentum={canDrag}
      dragTransition={{
        power: 0.42,
        timeConstant: 360,
        bounceStiffness: 280,
        bounceDamping: 30,
        modifyTarget: (target) => Math.round(target * 10) / 10,
      }}
      initial={false}
      animate={{
        opacity: 1,
        scale: dragging ? 1.07 : hovered && canDrag ? 1.03 : 1,
        left: `${leftPct}%`,
        top: `${topPct}%`,
      }}
      exit={reduced ? undefined : { opacity: 0, scale: 0.9 }}
      transition={{
        left: { type: "spring", stiffness: 180, damping: 22 },
        top: { type: "spring", stiffness: 180, damping: 22 },
        scale: { type: "spring", stiffness: 400, damping: 28 },
        opacity: { duration: 0.22 },
      }}
      style={{
        ...style,
        x,
        y,
        zIndex,
        rotate: liveRotate,
        rotateX: usePerspective ? rotateX : 0,
        rotateY: usePerspective ? rotateY : 0,
        transformPerspective: 1200,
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
      onMouseMove={handleMouseMove}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={handleMouseLeave}
      whileDrag={
        reduced
          ? undefined
          : {
              scale: 1.08,
              transition: { type: "spring", stiffness: 420, damping: 26 },
            }
      }
      className={cn(
        "absolute touch-manipulation select-none [transform-style:preserve-3d]",
        canDrag ? "cursor-grab active:cursor-grabbing" : "cursor-pointer",
        dragging && "drop-shadow-[0_28px_48px_rgba(0,0,0,0.65)]",
        className,
      )}
    >
      {children}
      {usePerspective ? (
        <motion.div
          style={{ opacity: glareOpacity }}
          className="pointer-events-none absolute inset-0 bg-gradient-to-br from-white/25 via-transparent to-transparent"
          aria-hidden
        />
      ) : null}
    </motion.div>
  );
}
