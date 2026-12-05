// Runs before each test file (react-scripts picks this file up by name).
//
// react-router 7 reads TextEncoder when it loads, and the jsdom of Jest 27
// (react-scripts 5) does not provide it, while every browser and Node do:
// without this, any test that imports a component using the router fails
// before its first line. Node's own implementation is the one browsers follow.
import { TextDecoder, TextEncoder } from "util";

if (typeof global.TextEncoder === "undefined") {
  Object.assign(global, { TextDecoder, TextEncoder });
}
