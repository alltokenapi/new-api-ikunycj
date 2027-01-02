import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
function Svg({ size = 18, className, children }) {
    return (_jsx("svg", { className: className, width: size, height: size, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: "1.8", strokeLinecap: "round", strokeLinejoin: "round", "aria-hidden": "true", children: children }));
}
export function ServerIcon(props) {
    return (_jsxs(Svg, { ...props, children: [_jsx("rect", { x: "2", y: "2", width: "20", height: "8", rx: "2" }), _jsx("rect", { x: "2", y: "14", width: "20", height: "8", rx: "2" }), _jsx("path", { d: "M6 6h.01M6 18h.01" })] }));
}
export function KeyRoundIcon(props) {
    return (_jsxs(Svg, { ...props, children: [_jsx("path", { d: "M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z" }), _jsx("circle", { cx: "16.5", cy: "7.5", r: ".5", fill: "currentColor" })] }));
}
export function BoxesIcon(props) {
    return (_jsxs(Svg, { ...props, children: [_jsx("path", { d: "M2.97 12.92A2 2 0 0 0 2 14.63v3.24a2 2 0 0 0 .97 1.71l3 1.8a2 2 0 0 0 2.06 0L12 19v-5.5l-5-3-4.03 2.42Z" }), _jsx("path", { d: "m7 16.5-4.74-2.85M7 16.5l5-3M7 16.5v5.17" }), _jsx("path", { d: "M12 13.5V19l3.97 2.38a2 2 0 0 0 2.06 0l3-1.8a2 2 0 0 0 .97-1.71v-3.24a2 2 0 0 0-.97-1.71L17 10.5l-5 3Z" }), _jsx("path", { d: "m17 16.5-5-3M17 16.5l4.74-2.85M17 16.5v5.17" }), _jsx("path", { d: "M7.97 4.42A2 2 0 0 0 7 6.13v4.37l5 3 5-3V6.13a2 2 0 0 0-.97-1.71l-3-1.8a2 2 0 0 0-2.06 0l-3 1.8Z" }), _jsx("path", { d: "M12 8 7.26 5.15M12 8l4.74-2.85M12 13.5V8" })] }));
}
export function SettingsIcon(props) {
    return (_jsxs(Svg, { ...props, children: [_jsx("circle", { cx: "12", cy: "12", r: "3" }), _jsx("path", { d: "M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" })] }));
}
export function ChannelIcon(props) {
    return (_jsxs(Svg, { ...props, children: [_jsx("path", { d: "M12 22v-5" }), _jsx("path", { d: "M9 8V2M15 8V2" }), _jsx("path", { d: "M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z" })] }));
}
export function ChevronDownIcon(props) {
    return (_jsx(Svg, { ...props, children: _jsx("path", { d: "m6 9 6 6 6-6" }) }));
}
