"use client";

import { useEffect, useRef, useState } from "react";

import { useReducedMotion } from "motion/react";

import { cn } from "@/lib/utils";

const VIDEO_KEY = /^video\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;

/** An uploaded transparent video (Live gift effects): "video/<uuid>". */
export function isVideoKey(key: string | undefined): key is string {
  return Boolean(key && VIDEO_KEY.test(key));
}

/** Same-origin URL of one stored file of a video gift (Cosmetics decides who may load it). */
export function videoFileUrl(key: string, name: "movie.webm" | "alpha.mp4" | "poster.png"): string | null {
  const m = VIDEO_KEY.exec(key);
  return m ? `/api/cosmetics/animations/${m[1]}/file/${name}` : null;
}

/**
 * WebM with an alpha channel plays transparent in Chromium and Firefox. WebKit
 * (Safari, and every browser on iOS) shows it opaque or not at all, so there
 * the colour-over-alpha MP4 is drawn through a small WebGL shader instead.
 */
function needsStackedMp4(): boolean {
  if (typeof navigator === "undefined") return false;
  const ua = navigator.userAgent;
  const ios = /iPhone|iPad|iPod/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1);
  const safari = /Safari\//.test(ua) && !/Chrome\/|Chromium\/|Edg\/|OPR\/|Firefox\//.test(ua);
  return ios || safari;
}

const VERTEX = `attribute vec2 p;varying vec2 uv;void main(){uv=vec2((p.x+1.0)/2.0,(1.0-p.y)/2.0);gl_Position=vec4(p,0.0,1.0);}`;
// Top half: colour. Bottom half: the alpha plane as grey.
const FRAGMENT = `precision mediump float;varying vec2 uv;uniform sampler2D t;void main(){vec3 c=texture2D(t,vec2(uv.x,uv.y*0.5)).rgb;float a=texture2D(t,vec2(uv.x,0.5+uv.y*0.5)).r;gl_FragColor=vec4(c*a,a);}`;

function shader(gl: WebGLRenderingContext, type: number, src: string) {
  const s = gl.createShader(type)!;
  gl.shaderSource(s, src);
  gl.compileShader(s);
  return s;
}

/** Draws a stacked colour/alpha video on a canvas, one texture upload per frame. */
function useStackedRenderer(video: React.RefObject<HTMLVideoElement | null>, canvas: React.RefObject<HTMLCanvasElement | null>, on: boolean) {
  useEffect(() => {
    const v = video.current;
    const c = canvas.current;
    if (!on || !v || !c) return;
    const gl = c.getContext("webgl", { premultipliedAlpha: true, alpha: true });
    if (!gl) return;
    const prog = gl.createProgram()!;
    gl.attachShader(prog, shader(gl, gl.VERTEX_SHADER, VERTEX));
    gl.attachShader(prog, shader(gl, gl.FRAGMENT_SHADER, FRAGMENT));
    gl.linkProgram(prog);
    gl.useProgram(prog);
    const buf = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
    const loc = gl.getAttribLocation(prog, "p");
    gl.enableVertexAttribArray(loc);
    gl.vertexAttribPointer(loc, 2, gl.FLOAT, false, 0, 0);
    const tex = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, tex);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    let raf = 0;
    const draw = () => {
      if (v.readyState >= 2 && v.videoWidth) {
        if (c.width !== v.videoWidth || c.height !== v.videoHeight / 2) {
          c.width = v.videoWidth;
          c.height = v.videoHeight / 2;
          gl.viewport(0, 0, c.width, c.height);
        }
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGB, gl.RGB, gl.UNSIGNED_BYTE, v);
        gl.clearColor(0, 0, 0, 0);
        gl.clear(gl.COLOR_BUFFER_BIT);
        gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      }
      raf = requestAnimationFrame(draw);
    };
    raf = requestAnimationFrame(draw);
    return () => {
      cancelAnimationFrame(raf);
      gl.deleteTexture(tex);
      gl.deleteBuffer(buf);
      gl.deleteProgram(prog);
    };
  }, [video, canvas, on]);
}

/**
 * Plays a transparent video gift. `once` plays one pass then calls onDone;
 * `loop` repeats. Sound plays only while `sound` is on (the viewer turned the
 * live sound on). Reduced motion shows the poster. `stretch` fills the box.
 */
export function VideoMovie({
  asset,
  mode = "once",
  sound = false,
  stretch = false,
  className,
  onDone,
  onReady,
}: {
  asset: string;
  mode?: "once" | "loop";
  sound?: boolean;
  stretch?: boolean;
  className?: string;
  onDone?: () => void;
  onReady?: (size: { width: number; height: number }) => void;
}) {
  const reduced = useReducedMotion();
  const [stacked] = useState(needsStackedMp4);
  const [failed, setFailed] = useState(false);
  const video = useRef<HTMLVideoElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const ready = useRef(onReady);
  const done = useRef(onDone);
  useEffect(() => {
    ready.current = onReady;
    done.current = onDone;
  });
  useStackedRenderer(video, canvas, stacked && !reduced && !failed);
  useEffect(() => {
    if (video.current) video.current.muted = !sound;
  }, [sound]);
  const fit = stretch ? "size-full object-fill" : "h-full w-auto max-w-none object-contain";
  const poster = videoFileUrl(asset, "poster.png");

  if (reduced || failed) {
    // eslint-disable-next-line @next/next/no-img-element -- a same-origin poster of a user upload, sized by its box
    return poster ? <img src={poster} alt="" className={cn(fit, className)} data-testid="video-movie" data-mode="poster" /> : null;
  }
  const src = videoFileUrl(asset, stacked ? "alpha.mp4" : "movie.webm");
  if (!src) return null;
  const events = {
    onLoadedMetadata: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      const v = e.currentTarget;
      ready.current?.({ width: v.videoWidth, height: stacked ? v.videoHeight / 2 : v.videoHeight });
      // Autoplay with sound needs the viewer's earlier gesture (live sound on); else play muted.
      v.play().catch(() => {
        v.muted = true;
        void v.play().catch(() => setFailed(true));
      });
    },
    onEnded: () => done.current?.(),
    onError: () => setFailed(true),
  };
  return stacked ? (
    <span className={cn("relative inline-block", stretch && "size-full", className)} data-testid="video-movie" data-mode="stacked" data-sound={sound ? "on" : "off"}>
      <video ref={video} src={src} muted={!sound} playsInline loop={mode === "loop"} preload="auto" className="hidden" {...events} />
      <canvas ref={canvas} className={fit} />
    </span>
  ) : (
    <video
      ref={video}
      src={src}
      muted={!sound}
      playsInline
      loop={mode === "loop"}
      preload="auto"
      className={cn(fit, className)}
      data-testid="video-movie"
      data-mode="webm"
      data-sound={sound ? "on" : "off"}
      {...events}
    />
  );
}
