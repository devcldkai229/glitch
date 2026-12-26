/**
 * Plays an uploaded SVGA 2.x movie ("svga/<uuid>", Live gift effects) like
 * the web SvgaMovie (apps/web/src/components/cosmetics/svga-movie.tsx), with
 * the same `svga` player running in a WebView. The page is local (the player
 * is vendored in src/third-party, no network or file access); the movie bytes are
 * fetched natively with the session header and handed over as a data URL, so
 * the session never enters the WebView. Sounds (stored apart by Cosmetics:
 * the frame player has no audio) are fetched the same way and played on the
 * movie's timeline while `sound` is on, as on the web. Reduced motion shows
 * the first frame and finishes after 1.5 s.
 *
 * `VideoGiftMovie` plays a transparent WebM gift ("video/<uuid>") in the same
 * kind of page: Android's WebView is Chromium, which draws WebM alpha.
 */
import { memo, useEffect, useMemo, useRef, useState, type ComponentType, type Ref } from "react";
import { StyleSheet, View, type StyleProp, type ViewStyle } from "react-native";
import { useReducedMotion } from "react-native-reanimated";
import { WebView as RNWebView, type WebViewMessageEvent } from "react-native-webview";
import type { AndroidWebViewProps } from "react-native-webview/lib/WebViewTypes";
import { api, BFF_URL, sessionHeaders } from "@/lib/api";
import { SVGA_LIB } from "@/third-party/svga-lib";

// The package's props type intersects iOS, Android and Windows props, which
// collapses to `never` under this TypeScript; the app is Android-only.
type WebViewHandle = { injectJavaScript(script: string): void };
const WebView = RNWebView as unknown as ComponentType<AndroidWebViewProps & { ref?: Ref<WebViewHandle> }>;

const SVGA_KEY = /^svga\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;
const VIDEO_KEY = /^video\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;

export const isSvgaKey = (key: string | undefined): key is string => Boolean(key && SVGA_KEY.test(key));
export const isVideoKey = (key: string | undefined): key is string => Boolean(key && VIDEO_KEY.test(key));

/** Poster of a transparent-video gift (shown with reduced motion or when the movie can't play). */
export function videoPosterUrl(key: string): string | null {
  const m = VIDEO_KEY.exec(key);
  return m ? `${BFF_URL}/api/cosmetics/animations/${m[1]}/file/poster.png` : null;
}

const PAGE = `<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">
<style>html,body{margin:0;padding:0;width:100%;height:100%;overflow:hidden;background:transparent}
canvas{display:block;width:100%;height:100%;object-fit:contain}</style></head>
<body><canvas id="c"></canvas><video id="v" playsinline style="display:none;width:100%;height:100%;object-fit:contain;background:transparent"></video><script>${SVGA_LIB.replace(/<\/script/gi, "<\\/script")}</script><script>
(function(){
  var post=function(m){window.ReactNativeWebView.postMessage(JSON.stringify(m));};
  var player=null,parser=null,t0=0,muted=false,sounds=[],timers=[];
  window.__glxSounds=function(list){
    var el=performance.now()-t0;
    list.forEach(function(s){
      var wait=s.start_ms-el,off=s.offset_ms/1000;
      if(wait<0){off+=-wait/1000;wait=0;}
      timers.push(setTimeout(function(){
        if(muted)return;
        var a=new Audio(s.data);a.volume=0.85;
        a.addEventListener('loadedmetadata',function(){if(off<a.duration)a.currentTime=off;});
        sounds.push(a);a.play().catch(function(){});
      },wait));
    });
  };
  window.__glxMute=function(m){muted=m;if(m)sounds.forEach(function(a){a.pause();});var v=document.getElementById('v');v.muted=m;};
  window.__glxVideo=function(o){
    (async function(){
      try{
        var blob=await (await fetch(o.data)).blob();
        var v=document.getElementById('v');
        document.getElementById('c').style.display='none';
        v.style.display='block';v.loop=!!o.loop;v.muted=!!o.muted;muted=!!o.muted;
        v.onloadedmetadata=function(){post({type:'ready',width:v.videoWidth,height:v.videoHeight});};
        v.onended=function(){post({type:'end'});};
        v.onerror=function(){post({type:'error',message:'video'});};
        v.src=URL.createObjectURL(blob);
        await v.play().catch(function(){v.muted=true;return v.play();});
      }catch(e){post({type:'error',message:String(e&&e.message||e)});}
    })();
  };
  window.__glxPlay=function(o){
    (async function(){
      try{
        var blob=await (await fetch(o.data)).blob();
        var url=URL.createObjectURL(blob);
        parser=new SVGA.Parser({isDisableWebWorker:true});
        var video=await parser.load(url);
        URL.revokeObjectURL(url);
        var c=document.getElementById('c');
        c.width=video.size.width;c.height=video.size.height;
        post({type:'ready',width:video.size.width,height:video.size.height});
        player=new SVGA.Player(c);
        player.setConfig({loop:o.loop?0:1,fillMode:'backwards',isUseIntersectionObserver:false});
        await player.mount(video);
        player.onEnd=function(){post({type:'end'});};
        if(o.still){
          var mid=Math.max(0,Math.floor((video.frames||2)/2));
          player.setConfig({startFrame:o.first?0:mid,endFrame:(o.first?0:mid)+1,loop:1});
        }
        player.start();t0=performance.now();
        if(!o.still)post({type:'started'});
      }catch(e){post({type:'error',message:String(e&&e.message||e)});}
    })();
  };
  post({type:'boot'});
})();
</script></body></html>`;

/** Biggest video the phone hands to the WebView as a data URL; larger ones show the poster. */
const MAX_VIDEO_BYTES = 12 << 20;

async function dataUrl(path: string, signal: AbortSignal, maxBytes = Infinity): Promise<string> {
  const res = await fetch(`${BFF_URL}${path}`, { headers: sessionHeaders(), signal });
  if (!res.ok) throw new Error(`movie ${res.status}`);
  if (Number(res.headers.get("content-length") ?? 0) > maxBytes) throw new Error("too big");
  const blob = await res.blob();
  if (blob.size > maxBytes) throw new Error("too big");
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result));
    r.onerror = () => reject(r.error ?? new Error("read failed"));
    r.readAsDataURL(blob);
  });
}

export const SvgaMovie = memo(function SvgaMovie({
  asset,
  mode = "once",
  still = false,
  sound = false,
  style,
  onDone,
  onReady,
}: {
  asset: string;
  mode?: "once" | "loop";
  /** A thumbnail: one frame from the middle, no motion. */
  still?: boolean;
  /** Play the movie's sounds (the viewer's gift sound setting). */
  sound?: boolean;
  style?: StyleProp<ViewStyle>;
  onDone?: () => void;
  onReady?: (size: { width: number; height: number }) => void;
}) {
  const uuid = SVGA_KEY.exec(asset)?.[1];
  const reduced = useReducedMotion();
  const web = useRef<WebViewHandle>(null);
  const [data, setData] = useState<string | null>(null);
  const [booted, setBooted] = useState(false);
  const [failed, setFailed] = useState(false);
  const cb = useRef({ onDone, onReady });
  useEffect(() => {
    cb.current = { onDone, onReady };
  }, [onDone, onReady]);

  useEffect(() => {
    if (!uuid) return;
    const ctl = new AbortController();
    dataUrl(`/api/cosmetics/animations/${uuid}`, ctl.signal).then(setData, () => {
      if (ctl.signal.aborted) return;
      setFailed(true);
      cb.current.onDone?.();
    });
    return () => ctl.abort();
  }, [uuid]);

  const frozen = still || reduced;
  useEffect(() => {
    if (!data || !booted) return;
    const args = JSON.stringify({ data, loop: mode === "loop" && !frozen, still: frozen, first: !still && reduced });
    web.current?.injectJavaScript(`window.__glxPlay(${args});true;`);
    if (reduced && !still) {
      const id = setTimeout(() => cb.current.onDone?.(), 1500);
      return () => clearTimeout(id);
    }
  }, [data, booted, mode, frozen, still, reduced]);

  // Muting mid-movie silences what is playing.
  useEffect(() => {
    if (booted) web.current?.injectJavaScript(`window.__glxMute(${!sound});true;`);
  }, [sound, booted]);

  // Sounds: the clip list from Cosmetics, each clip fetched natively, then
  // scheduled on the movie's timeline (late clips start part-way in).
  const soundRef = useRef(sound);
  useEffect(() => {
    soundRef.current = sound;
  }, [sound]);
  const loadSounds = async () => {
    if (!uuid || !soundRef.current) return;
    try {
      const meta = await api<{ audio?: { n: number; start_ms: number; offset_ms: number }[] }>("GET", `/api/gw/cosmetics/v1/animations/${uuid}`);
      const clips = meta.audio ?? [];
      if (!clips.length) return;
      const signal = new AbortController().signal;
      const list = await Promise.all(
        clips.slice(0, 8).map(async (c) => ({ data: await dataUrl(`/api/cosmetics/animations/${uuid}/audio/${c.n}`, signal, 4 << 20), start_ms: c.start_ms, offset_ms: c.offset_ms })),
      );
      web.current?.injectJavaScript(`window.__glxSounds(${JSON.stringify(list)});true;`);
    } catch {
      // A movie without its sounds is still a gift.
    }
  };

  const source = useMemo(() => ({ html: PAGE }), []);
  const onMessage = (e: WebViewMessageEvent) => {
    let m: { type?: string; width?: number; height?: number };
    try {
      m = JSON.parse(e.nativeEvent.data) as typeof m;
    } catch {
      return;
    }
    if (m.type === "boot") setBooted(true);
    else if (m.type === "ready" && m.width && m.height) cb.current.onReady?.({ width: m.width, height: m.height });
    else if (m.type === "started") void loadSounds();
    else if (m.type === "end" && !frozen) cb.current.onDone?.();
    else if (m.type === "error") {
      setFailed(true);
      cb.current.onDone?.();
    }
  };

  if (!uuid || failed) return null;
  return (
    <View pointerEvents="none" style={style}>
      <WebView
        ref={web}
        source={source}
        originWhitelist={["about:blank"]}
        onShouldStartLoadWithRequest={(r: { url: string }) => r.url === "about:blank" || r.url.startsWith("data:")}
        onMessage={onMessage}
        javaScriptEnabled
        domStorageEnabled={false}
        allowFileAccess={false}
        setSupportMultipleWindows={false}
        cacheEnabled={false}
        mediaPlaybackRequiresUserAction={false}
        androidLayerType="hardware"
        style={styles.web}
        containerStyle={styles.web}
      />
    </View>
  );
});

/**
 * A transparent WebM gift played once (or looped) in a local page. Its own
 * audio plays only while `sound` is on. Calls onFail when it cannot play
 * (too big, an error), so the caller can show the poster instead.
 */
export const VideoGiftMovie = memo(function VideoGiftMovie({
  asset,
  mode = "once",
  sound = false,
  style,
  onDone,
  onReady,
  onFail,
}: {
  asset: string;
  mode?: "once" | "loop";
  sound?: boolean;
  style?: StyleProp<ViewStyle>;
  onDone?: () => void;
  onReady?: (size: { width: number; height: number }) => void;
  onFail?: () => void;
}) {
  const uuid = VIDEO_KEY.exec(asset)?.[1];
  const web = useRef<WebViewHandle>(null);
  const [data, setData] = useState<string | null>(null);
  const [booted, setBooted] = useState(false);
  const [failed, setFailed] = useState(false);
  const cb = useRef({ onDone, onReady, onFail });
  useEffect(() => {
    cb.current = { onDone, onReady, onFail };
  }, [onDone, onReady, onFail]);
  const soundRef = useRef(sound);
  useEffect(() => {
    soundRef.current = sound;
    if (booted) web.current?.injectJavaScript(`window.__glxMute(${!sound});true;`);
  }, [sound, booted]);

  useEffect(() => {
    if (!uuid) return;
    const ctl = new AbortController();
    dataUrl(`/api/cosmetics/animations/${uuid}/file/movie.webm`, ctl.signal, MAX_VIDEO_BYTES).then(setData, () => {
      if (ctl.signal.aborted) return;
      setFailed(true);
      cb.current.onFail?.();
    });
    return () => ctl.abort();
  }, [uuid]);

  useEffect(() => {
    if (!data || !booted) return;
    const args = JSON.stringify({ data, loop: mode === "loop", muted: !soundRef.current });
    web.current?.injectJavaScript(`window.__glxVideo(${args});true;`);
  }, [data, booted, mode]);

  const source = useMemo(() => ({ html: PAGE }), []);
  const onMessage = (e: WebViewMessageEvent) => {
    let m: { type?: string; width?: number; height?: number };
    try {
      m = JSON.parse(e.nativeEvent.data) as typeof m;
    } catch {
      return;
    }
    if (m.type === "boot") setBooted(true);
    else if (m.type === "ready" && m.width && m.height) cb.current.onReady?.({ width: m.width, height: m.height });
    else if (m.type === "end") cb.current.onDone?.();
    else if (m.type === "error") {
      setFailed(true);
      cb.current.onFail?.();
    }
  };

  if (!uuid || failed) return null;
  return (
    <View pointerEvents="none" style={style}>
      <WebView
        ref={web}
        source={source}
        originWhitelist={["about:blank"]}
        onShouldStartLoadWithRequest={(r: { url: string }) => r.url === "about:blank" || r.url.startsWith("data:") || r.url.startsWith("blob:")}
        onMessage={onMessage}
        javaScriptEnabled
        domStorageEnabled={false}
        allowFileAccess={false}
        setSupportMultipleWindows={false}
        cacheEnabled={false}
        mediaPlaybackRequiresUserAction={false}
        androidLayerType="hardware"
        style={styles.web}
        containerStyle={styles.web}
      />
    </View>
  );
});

const styles = StyleSheet.create({ web: { flex: 1, backgroundColor: "transparent" } });
