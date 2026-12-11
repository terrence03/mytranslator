import React from "react";
import ReactDOM from "react-dom/client";
import "../bindings/events";
import Popup from "./windows/popup/Popup";
import Settings from "./windows/settings/Settings";
import "./index.css";

// 依 URL hash 路由：設定視窗 "/"，翻譯彈窗 "/#popup"
const isPopup = location.hash === "#popup";

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>{isPopup ? <Popup /> : <Settings />}</React.StrictMode>,
);
