/**
 * Plays an uploaded SVGA 2.x movie ("svga/<uuid>", Live gift effects) like
 * the web SvgaMovie (apps/web/src/components/cosmetics/svga-movie.tsx), with
 * the same `svga` player running in a WebView. The page is local (the player
 * is vendored in src/third-party, no network or file access); the movie bytes are
 * fetched natively with the session header and handed over as a data URL, so
 * the session never enters the WebView. No sound on the phone yet. Reduced
 * motion shows the first frame and finishes after 1.5 s.
 */
import { memo, useEffect, useMemo, useRef, useState, type ComponentType, type Ref } from "react";
import { StyleSheet, View, type StyleProp, type ViewStyle } from "react-native";
import { useReducedMotion } from "react-native-reanimated";
import { WebView as RNWebView, type WebViewMessageEvent } from "react-native-webview";
import type { AndroidWebViewProps } from "react-native-webview/lib/WebViewTypes";
import { BFF_URL, sessionHeaders } from "@/lib/api";
import { SVGA_LIB } from "@/third-party/svga-lib";

// The package's props type intersects iOS, Android and Windows props, which
// collapses to `never` under this TypeScript; the app is Android-only.
type WebViewHandle = { injectJavaScript(script: string): void };
const WebView = RNWebView as unknown as ComponentType<AndroidWebViewProps & { ref?: Ref<WebViewHandle> }>;

const SVGA_KEY = /^svga\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;
const VIDEO_KEY = /^video\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;

export const isSvgaKey = (key: string | undefined): key is string => Boolean(key && SVGA_KEY.test(key));
export const isVideoKey = (key: string | undefined): key is string => Boolean(key && VIDEO_KEY.test(key));

/** Poster of a transparent-video gift (the phone shows the poster, not the movie). */
export function videoPosterUrl(key: string): string | null {
  const m = VIDEO_KEY.exec(key);
  return m ? `${BFF_URL}/api/cosmetics/animations/${m[1]}/file/poster.png` : null;
}

const PAGE = `<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">
<style>html,body{margin:0;padding:0;width:100%;height:100%;overflow:hidden;background:transparent}
canvas{display:block;width:100%;height:100%;object-fit:contain}</style></head>
<body><canvas id="c"></canvas><script>${SVGA_LIB.replace(/<\/script/gi, "<\\/script")}</script><script>
(function(){
  var post=function(m){window.ReactNativeWebView.postMessage(JSON.stringify(m));};
  var player=null,parser=null;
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
        player.start();
      }catch(e){post({type:'error',message:String(e&&e.message||e)});}
    })();
  };
  post({type:'boot'});
})();
</script></body></html>`;

async function movieDataUrl(uuid: string, signal: AbortSignal): Promise<string> {
  const res = await fetch(`${BFF_URL}/api/cosmetics/animations/${uuid}`, { headers: sessionHeaders(), signal });
  if (!res.ok) throw new Error(`svga ${res.status}`);
  const blob = await res.blob();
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
  style,
  onDone,
  onReady,
}: {
  asset: string;
  mode?: "once" | "loop";
  /** A thumbnail: one frame from the middle, no motion. */
  still?: boolean;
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
    movieDataUrl(uuid, ctl.signal).then(setData, () => {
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
        androidLayerType="hardware"
        style={styles.web}
        containerStyle={styles.web}
      />
    </View>
  );
});

const styles = StyleSheet.create({ web: { flex: 1, backgroundColor: "transparent" } });
