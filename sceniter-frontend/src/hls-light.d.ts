// hls.js/light používá stejné veřejné API jako hls.js (bez DRM, HLS titulků a
// alternativního audia), ale package.json k tomuto subpathu nedodává vlastní .d.ts.
declare module 'hls.js/light' {
  export * from 'hls.js'
  export { default } from 'hls.js'
}
