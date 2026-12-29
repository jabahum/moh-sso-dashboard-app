import ReactDOM from "react-dom/client";
import { Provider } from "react-redux";

import App from "./app/App";
import { store } from "@moh-sso/state";
import "leaflet/dist/leaflet.css";

import "./index.scss";
import { AuthBootstrap } from "@moh-sso/auth";
import { preloadActiveMicrofrontend } from "./app/microfrontends/orchestrator";
import { applyBranding } from "./portal";

applyBranding();

// Tells modules they run inside the portal, which draws the header, application
// switcher, profile, sign-out and side panel itself. Same name as
// PORTAL_HOST_ATTRIBUTE in @moh-sso/ui, written out because the shell builds
// against a released @moh-sso/ui. Set before any module loads.
document.documentElement.setAttribute("data-moh-portal", "");

// Fetch the current route's microfrontend while authentication runs.
preloadActiveMicrofrontend();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <Provider store={store}>
    <AuthBootstrap />
    <App />
  </Provider>,
);
