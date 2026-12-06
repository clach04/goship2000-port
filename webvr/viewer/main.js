import * as THREE from 'three';
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js';
import { OrbitControls } from 'three/addons/controls/OrbitControls.js';
import { VRButton } from 'three/addons/webxr/VRButton.js';
import { buildAppearanceGroups } from './appearance-ranges.mjs';

const MODEL_FILES = ['009.glb', '058.glb', '059.glb', '122.glb', '123.glb', '138.glb', '139.glb'];
const panel = document.querySelector('#panel');
const modelSelect = document.querySelector('#model-select');
const paletteSelect = document.querySelector('#palette-select');
const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: false });
renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
renderer.setSize(window.innerWidth, window.innerHeight);
renderer.outputColorSpace = THREE.SRGBColorSpace;
renderer.xr.enabled = true;
renderer.shadowMap.enabled = false;
document.body.appendChild(renderer.domElement);

const scene = new THREE.Scene();
scene.background = new THREE.Color(0x081018);
const camera = new THREE.PerspectiveCamera(55, window.innerWidth / window.innerHeight, 0.01, 100);
camera.position.set(8, 5, 10);
scene.add(camera);
const controls = new OrbitControls(camera, renderer.domElement);
controls.enableDamping = true;
controls.target.set(0, 1, 0);
controls.update();
scene.add(new THREE.HemisphereLight(0xddeeff, 0x24303a, 1.6));
const keyLight = new THREE.DirectionalLight(0xffffff, 2.1);
keyLight.position.set(6, 10, 8);
scene.add(keyLight);
const grid = new THREE.GridHelper(40, 40, 0x4c829e, 0x20323d);
scene.add(grid);
const root = new THREE.Group();
root.name = 'Aircraft-0';
scene.add(root);

let model = null;
let currentModelFile = '009.glb';
let diagnosticNormals = false;
let wireframe = false;
let helpVisible = true;
let modelMenuOpen = false;
let paletteMenuOpen = false;
let modelSelection = 0;
let paletteSelection = 0;
let modelStatus = 'Loading 009.glb…';
let lastMenuNavigation = 0;
let loadRequestId = 0;
let modelLoading = false;
let fps = 0;
let fpsFrameCount = 0;
let fpsWindowStart = performance.now();
let paletteEntries = [];
let paletteData = null;
const paletteCache = new Map();
const previousButtons = new Map();

const xrHud = createXrHud();
camera.add(xrHud);
xrHud.visible = false;

for (const file of MODEL_FILES) {
  const option = document.createElement('option');
  option.value = file;
  option.textContent = file;
  modelSelect.append(option);
}
modelSelect.value = currentModelFile;
modelSelect.addEventListener('change', () => loadModel(modelSelect.value));
paletteSelect.addEventListener('change', () => {
  paletteSelection = Math.max(0, paletteSelect.selectedIndex);
  applySelectedPalette();
});

const xrButton = VRButton.createButton(renderer);
xrButton.id = 'xr-button';
document.body.appendChild(xrButton);
renderer.xr.addEventListener('sessionstart', () => {
  resetAircraft();
  modelMenuOpen = false;
  paletteMenuOpen = false;
  xrHud.visible = true;
  previousButtons.clear();
  fps = 0;
  fpsFrameCount = 0;
  fpsWindowStart = performance.now();
});
renderer.xr.addEventListener('sessionend', () => {
  root.position.set(0, 0, 0);
  root.rotation.set(0, 0, 0);
  xrHud.visible = false;
  modelMenuOpen = false;
  paletteMenuOpen = false;
  previousButtons.clear();
});

const loader = new GLTFLoader();
const manifestPromise = loadPaletteManifest();
loadModel(currentModelFile);

async function loadPaletteManifest() {
  try {
    const response = await fetch('./local/appearance-manifest.json', { cache: 'no-store' });
    if (!response.ok) throw new Error(`appearance manifest HTTP ${response.status}`);
    const manifest = await response.json();
    if (!Array.isArray(manifest.palettes)) throw new Error('manifest palettes must be an array');
    paletteEntries = manifest.palettes.filter((entry) => entry && typeof entry.name === 'string' && typeof entry.file === 'string');
    paletteSelect.replaceChildren();
    paletteEntries.forEach((entry, index) => {
      const option = document.createElement('option');
      option.value = String(index);
      option.textContent = entry.name;
      paletteSelect.append(option);
    });
    paletteSelection = 0;
    return manifest;
  } catch (error) {
    paletteEntries = [];
    paletteSelect.replaceChildren();
    const option = document.createElement('option');
    option.value = '';
    option.textContent = 'No local palettes';
    paletteSelect.append(option);
    return null;
  }
}

async function loadPalette(entry) {
  if (paletteCache.has(entry.file)) return paletteCache.get(entry.file);
  // Manifest files are generated locally, but still reject absolute/traversal paths.
  if (entry.file.startsWith('/') || entry.file.split(/[\\/]/).includes('..')) {
    throw new Error(`unsafe palette path ${entry.file}`);
  }
  const response = await fetch(`./local/${entry.file}`, { cache: 'no-store' });
  if (!response.ok) throw new Error(`palette ${entry.name} HTTP ${response.status}`);
  const data = await response.json();
  if (typeof data.palette_rgb6_base64 !== 'string' || !data.models || typeof data.models !== 'object') {
    throw new Error(`palette ${entry.name} has no RGB6 table or model mappings`);
  }
  paletteCache.set(entry.file, data);
  return data;
}

function loadModel(file) {
  if (!MODEL_FILES.includes(file)) return;
  const requestId = ++loadRequestId;
  modelLoading = true;
  modelSelection = MODEL_FILES.indexOf(file);
  modelStatus = `Loading ${file}…`;
  modelSelect.value = file;
  panel.textContent = modelStatus;
  loader.load(`./${file}`, async (gltf) => {
    const nextModel = gltf.scene;
    if (requestId !== loadRequestId) { disposeObject(nextModel); return; }
    nextModel.updateWorldMatrix(true, true);
    const sourceBox = new THREE.Box3().setFromObject(nextModel);
    const sourceSize = sourceBox.getSize(new THREE.Vector3());
    const sourceCenter = sourceBox.getCenter(new THREE.Vector3());
    const maxDimension = Math.max(sourceSize.x, sourceSize.y, sourceSize.z);
    if (!Number.isFinite(maxDimension) || maxDimension <= 0) {
      modelLoading = false;
      modelStatus = `${file} has no visible-size geometry`;
      panel.textContent = modelStatus;
      disposeObject(nextModel);
      return;
    }
    const scale = 4 / maxDimension;
    nextModel.scale.setScalar(scale);
    nextModel.position.set(-sourceCenter.x * scale, -sourceBox.min.y * scale, -sourceCenter.z * scale);
    nextModel.traverse((node) => {
      if (!node.isMesh) return;
      node.frustumCulled = true;
      if (!node.geometry.attributes.normal) node.geometry.computeVertexNormals();
      node.userData.viewerBaseMaterials = [makeDiagnosticMaterial()];
      node.userData.viewerNormalMaterials = [makeNormalMaterial()];
      node.material = node.userData.viewerBaseMaterials[0];
    });
    if (requestId !== loadRequestId) { disposeObject(nextModel); return; }
    if (model) { root.remove(model); disposeObject(model); }
    model = nextModel;
    currentModelFile = file;
    modelLoading = false;
    root.add(model);
    // Keep the neutral model visible even if local appearance loading fails.
    modelStatus = `Loaded ${file} — neutral`;
    panel.textContent = formatStatus(file, sourceSize, sourceSize, maxDimension, scale, 'neutral');
    if (renderer.xr.isPresenting) closeMenus();
    await manifestPromise;
    if (requestId === loadRequestId && paletteEntries.length) await applySelectedPalette();
  }, (event) => {
    if (requestId === loadRequestId && event.total) {
      modelStatus = `Loading ${file}… ${Math.round(event.loaded / event.total * 100)}%`;
      panel.textContent = modelStatus;
    }
  }, (error) => {
    if (requestId !== loadRequestId) return;
    modelLoading = false;
    modelStatus = `Could not load ${file}: ${error.message || error}`;
    panel.textContent = `${modelStatus}\nPrevious model remains loaded.`;
    modelSelect.value = currentModelFile;
  });
}

async function applySelectedPalette() {
  if (!model || paletteEntries.length === 0) return;
  const entry = paletteEntries[paletteSelection];
  if (!entry) return;
  try {
    const data = await loadPalette(entry);
    const modelId = currentModelFile.slice(0, 3);
    const mapping = data.models[modelId];
    if (!mapping || !Array.isArray(mapping.primitives)) throw new Error(`${entry.name} has no mapping for model ${modelId}`);
    applyAppearance(model, mapping, data.palette_rgb6_base64);
    paletteData = data;
    modelStatus = `Loaded ${currentModelFile} — ${entry.name}`;
    panel.textContent = formatStatus(currentModelFile, null, null, 0, 0, entry.name);
  } catch (error) {
    // Do not replace/dispose the current visible material set on a failed load.
    modelStatus = `Appearance failed (${entry.name}): ${error.message || error}; previous appearance retained`;
    panel.textContent = modelStatus;
    console.error(modelStatus, error);
  }
}

function applyAppearance(object, mapping, paletteBase64) {
  const decoded = atob(paletteBase64);
  if (decoded.length !== 768) throw new Error(`RGB6 palette has ${decoded.length} bytes; expected 768`);
  const palette = Array.from({ length: 256 }, (_, index) => {
    const rgb = [0, 1, 2].map((channel) => decoded.charCodeAt(index * 3 + channel));
    if (rgb.some((component) => component > 63)) throw new Error(`palette entry ${index} is outside RGB6 range`);
    const color = new THREE.Color();
    color.setRGB(...rgb.map((value) => ((value << 2) | (value >> 4)) / 255), THREE.SRGBColorSpace);
    return new THREE.MeshBasicMaterial({ color, side: THREE.DoubleSide, transparent: false, opacity: 1, wireframe });
  });
  const diagnostic = makeDiagnosticMaterial();
  const materials = [...palette, diagnostic];
  const normalMaterials = materials.map(() => makeNormalMaterial());
  const meshes = [];
  object.traverse((node) => { if (node.isMesh) meshes.push(node); });
  if (meshes.length !== 1) throw new Error(`expected one GLB mesh, found ${meshes.length}`);
  const mesh = meshes[0];
  const triangleCount = Math.floor((mesh.geometry.index?.count ?? 0) / 3);
  const result = buildAppearanceGroups(mapping.primitives, triangleCount);
  // Build and validate everything before replacing the current visible materials.
  const oldMaterials = new Set([...(mesh.userData.viewerBaseMaterials || []), ...(mesh.userData.viewerNormalMaterials || [])]);
  mesh.geometry.clearGroups();
  for (const group of result.groups) mesh.geometry.addGroup(group.start * 3, group.count * 3, group.materialIndex);
  mesh.userData.viewerBaseMaterials = materials;
  mesh.userData.viewerNormalMaterials = normalMaterials;
  mesh.material = diagnosticNormals ? normalMaterials : materials;
  for (const old of oldMaterials) old.dispose();
  return result;
}

function disposeObject(object) {
  object.traverse((node) => {
    if (!node.isMesh) return;
    node.geometry?.dispose();
    const materials = [...(Array.isArray(node.material) ? node.material : [node.material]), ...(node.userData.viewerBaseMaterials || []), ...(node.userData.viewerNormalMaterials || [])];
    for (const material of new Set(materials)) material?.dispose();
  });
}
function makeDiagnosticMaterial() {
  return new THREE.MeshStandardMaterial({ color: 0x879aa8, metalness: 0, roughness: 0.78, side: THREE.DoubleSide, wireframe });
}
function makeNormalMaterial() { return new THREE.MeshNormalMaterial({ side: THREE.DoubleSide, wireframe }); }
function formatDimensions(value) { return `${value.x.toFixed(3)} × ${value.y.toFixed(3)} × ${value.z.toFixed(3)}`; }
function formatStatus(file, sourceSize, size, maxDimension, scale, appearance) {
  return [`Aircraft model: ${file} — ${appearance}`, ...(sourceSize ? [`Source extent: ${formatDimensions(sourceSize)} (source units)`] : []), ...(size ? [`Viewer extent: ${formatDimensions(size)} (normalized units)`] : []), maxDimension ? `Display scale: ${scale.toPrecision(4)}× (source max ${maxDimension.toPrecision(4)})` : '', `WebXR API: ${'xr' in navigator ? 'present' : 'not present'}`, 'Desktop: drag = orbit, wheel = zoom', 'Keys: N = normals  W = wireframe  B = grid'].filter(Boolean).join('\n');
}
function updateMaterials() {
  if (!model) return;
  model.traverse((node) => {
    if (!node.isMesh || !node.userData.viewerBaseMaterials) return;
    const materials = diagnosticNormals ? node.userData.viewerNormalMaterials : node.userData.viewerBaseMaterials;
    for (const material of materials) material.wireframe = wireframe;
    node.material = materials.length === 1 ? materials[0] : materials;
  });
}
function setWireframe(enabled) { wireframe = enabled; updateMaterials(); updateButton('wireframe', wireframe); }
function setNormals(enabled) { diagnosticNormals = enabled; updateMaterials(); updateButton('normals', diagnosticNormals); }
function setGrid(enabled) { grid.visible = enabled; updateButton('grid', grid.visible); }
function updateButton(name, enabled) { const button = document.querySelector(`[data-toggle="${name}"]`); if (button) button.setAttribute('aria-pressed', String(enabled)); }
for (const button of document.querySelectorAll('[data-toggle]')) button.addEventListener('click', () => {
  const enabled = button.getAttribute('aria-pressed') !== 'true';
  if (button.dataset.toggle === 'normals') setNormals(enabled);
  if (button.dataset.toggle === 'wireframe') setWireframe(enabled);
  if (button.dataset.toggle === 'grid') setGrid(enabled);
});
window.addEventListener('keydown', (event) => {
  const key = event.key.toLowerCase();
  if (key === 'n') setNormals(!diagnosticNormals);
  else if (key === 'w') setWireframe(!wireframe);
  else if (key === 'b') setGrid(!grid.visible);
});

function createXrHud() {
  const canvas = document.createElement('canvas'); canvas.width = 1024; canvas.height = 768;
  const context = canvas.getContext('2d');
  const texture = new THREE.CanvasTexture(canvas); texture.colorSpace = THREE.SRGBColorSpace;
  const hud = new THREE.Mesh(new THREE.PlaneGeometry(1.55, 1.16), new THREE.MeshBasicMaterial({ map: texture, transparent: true, depthTest: false, side: THREE.DoubleSide }));
  hud.position.set(0, -0.22, -1.5); hud.renderOrder = 1000;
  hud.userData.draw = (lines) => {
    context.clearRect(0, 0, canvas.width, canvas.height); context.fillStyle = 'rgba(3, 10, 18, 0.88)'; context.fillRect(0, 0, canvas.width, canvas.height);
    context.strokeStyle = '#7cb5d3'; context.lineWidth = 4; context.strokeRect(4, 4, canvas.width - 8, canvas.height - 8);
    context.font = '30px monospace'; context.fillStyle = '#e6f4ff'; lines.forEach((line, index) => context.fillText(line, 28, 48 + index * 39, 960)); texture.needsUpdate = true;
  };
  return hud;
}
function updateFps(now) { fpsFrameCount++; const elapsed = now - fpsWindowStart; if (elapsed >= 500) { fps = Math.round(fpsFrameCount * 1000 / elapsed); fpsFrameCount = 0; fpsWindowStart = now; } }
function readControllers() {
  const session = renderer.xr.getSession(); if (!session) return [];
  const state = [];
  const lines = modelMenuOpen ? ['MODEL SELECT', 'Left stick: choose; trigger: load', 'Left grip: close model menu'] : paletteMenuOpen ? ['PALETTE SELECT', 'Right stick: choose; trigger: apply', 'Right grip: close palette menu'] : ['QUEST INPUT TEST', 'Right stick: roll / pitch', 'Left stick: yaw / collective', 'A/X: reset  B: help  Y: grid', 'Left grip: models; Right grip: palettes'];
  const sources = [...session.inputSources].filter((source) => source.gamepad);
  let leftY = 0, rightY = 0;
  for (const source of sources) {
    const hand = source.handedness || 'unknown'; const gamepad = source.gamepad; const axis = gamepad.axes.length >= 4 ? gamepad.axes.length - 2 : 0;
    const stickX = gamepad.axes[axis] ?? 0, stickY = gamepad.axes[axis + 1] ?? 0; const buttons = gamepad.buttons;
    const previous = previousButtons.get(hand) || {}; const pressed = (i) => Boolean(buttons[i]?.pressed); const rising = (i) => pressed(i) && !previous[i];
    state.push({ hand, stickX: deadZone(stickX), stickY: deadZone(stickY) });
    lines.push(`${hand} stick ${stickX.toFixed(2)}, ${stickY.toFixed(2)}`);
    if (hand === 'left') leftY = deadZone(stickY); if (hand === 'right') rightY = deadZone(stickY);
    if (rising(4)) resetAircraft();
    if (hand === 'right' && rising(5)) toggleHelp();
    if (hand === 'left' && rising(5)) setGrid(!grid.visible);
    if (hand === 'left' && rising(1)) modelMenuOpen ? closeMenus() : openModelMenu();
    if (hand === 'right' && rising(1)) paletteMenuOpen ? closeMenus() : openPaletteMenu();
    if (modelMenuOpen && hand === 'left' && rising(0)) loadModel(MODEL_FILES[modelSelection]);
    if (paletteMenuOpen && hand === 'right' && rising(0)) applySelectedPalette();
    previousButtons.set(hand, Object.fromEntries(buttons.map((button, index) => [index, Boolean(button.pressed)])));
  }
  const now = performance.now();
  if (modelMenuOpen && Math.abs(leftY) > 0.55 && now - lastMenuNavigation > 260) { modelSelection = (modelSelection + (leftY < 0 ? -1 : 1) + MODEL_FILES.length) % MODEL_FILES.length; lastMenuNavigation = now; }
  if (paletteMenuOpen && paletteEntries.length && Math.abs(rightY) > 0.55 && now - lastMenuNavigation > 260) { paletteSelection = (paletteSelection + (rightY < 0 ? -1 : 1) + paletteEntries.length) % paletteEntries.length; paletteSelect.selectedIndex = paletteSelection; lastMenuNavigation = now; }
  drawHud(lines); return state;
}
function drawHud(lines) {
  if (modelMenuOpen) { lines.push(''); MODEL_FILES.forEach((file, index) => lines.push(`${index === modelSelection ? '>' : ' '} ${file}${file === currentModelFile ? ' (loaded)' : ''}`)); }
  if (paletteMenuOpen) { lines.push(''); paletteEntries.forEach((entry, index) => lines.push(`${index === paletteSelection ? '>' : ' '} ${entry.name}`)); }
  if (!modelMenuOpen && !paletteMenuOpen) lines.push(`Current model: ${currentModelFile}`, `Palette: ${paletteEntries[paletteSelection]?.name || 'none / neutral'}`);
  if (modelStatus.includes('failed') || modelLoading) lines.push(modelStatus);
  lines.push(`Render loop: ${fps} FPS`); xrHud.userData.draw(lines.slice(0, 18));
}
function openModelMenu() { modelMenuOpen = true; paletteMenuOpen = false; modelSelection = Math.max(0, MODEL_FILES.indexOf(currentModelFile)); xrHud.visible = true; }
function openPaletteMenu() { paletteMenuOpen = true; modelMenuOpen = false; xrHud.visible = true; }
function closeMenus() { modelMenuOpen = false; paletteMenuOpen = false; xrHud.visible = helpVisible; }
function toggleHelp() { helpVisible = !helpVisible; if (!modelMenuOpen && !paletteMenuOpen) xrHud.visible = helpVisible; }
function deadZone(value, threshold = 0.12) { return Math.abs(value) < threshold ? 0 : value; }
function resetAircraft() { root.position.set(0, 0, -6); root.rotation.set(0, 0, 0); }
function updateAircraftControls(state, dt) {
  const left = state.find((item) => item.hand === 'left'), right = state.find((item) => item.hand === 'right'); dt = Math.min(dt, 0.05);
  if (right) { root.rotation.z = THREE.MathUtils.clamp(root.rotation.z - right.stickX * dt * 0.9, -0.8, 0.8); root.rotation.x = THREE.MathUtils.clamp(root.rotation.x + right.stickY * dt * 0.7, -0.8, 0.8); }
  if (left) { root.rotation.y -= left.stickX * dt * 0.7; root.position.y = THREE.MathUtils.clamp(root.position.y - left.stickY * dt * 1.2, -2, 4); }
}
window.addEventListener('resize', () => { camera.aspect = window.innerWidth / window.innerHeight; camera.updateProjectionMatrix(); renderer.setSize(window.innerWidth, window.innerHeight); });
const clock = new THREE.Clock();
renderer.setAnimationLoop((timestamp) => { const now = Number.isFinite(timestamp) ? timestamp : performance.now(); updateFps(now); const dt = clock.getDelta(); if (renderer.xr.isPresenting) { const state = readControllers(); if (!modelMenuOpen && !paletteMenuOpen) updateAircraftControls(state, dt); } else controls.update(); renderer.render(scene, camera); });
