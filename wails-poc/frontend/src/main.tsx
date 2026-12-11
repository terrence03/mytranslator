import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../bindings/events";
import Settings from "./Settings";
import Popup from "./Popup";
import "./style.css";

// 依 URL hash 路由：主視窗 "/"，翻譯彈窗 "/#popup"
const isPopup = location.hash === "#popup";
document.body.classList.add(isPopup ? "popup" : "main");

createRoot(document.getElementById("root")!).render(
  <StrictMode>{isPopup ? <Popup /> : <Settings />}</StrictMode>,
);
