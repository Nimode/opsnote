import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import dayjs from "dayjs";
import dayjsUtc from "dayjs/plugin/utc";

import App from "./App";
import "./i18n";
import "./index.css";
import "./global.css";

dayjs.extend(dayjsUtc);

// 清除旧版升级提示缓存。
localStorage.removeItem("certimate-ui-newver");

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>
);
