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

// Fetch the current route's microfrontend while authentication runs.
preloadActiveMicrofrontend();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <Provider store={store}>
    <AuthBootstrap />
    <App />
  </Provider>,
);
