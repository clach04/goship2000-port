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
let helpBeforeMenu = true;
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
let appearanceManifest = null;
let currentAppearance = null;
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

function addPaletteOption(name, value) {
  const option = document.createElement('option');
  option.value = value;
  option.textContent = name;
  paletteSelect.append(option);
}
addPaletteOption('Neutral', 'neutral');
paletteSelect.value = 'neutral';
paletteSelect.addEventListener('change', () => {
  paletteSelection = paletteSelect.selectedIndex;
  reloadCurrentAppearance();
});

const xrButton = VRButton.createButton(renderer);
xrButton.id = 'xr-button';
document.body.appendChild(xrButton);

renderer.xr.addEventListener('sessionstart', () => {
  resetAircraft();
  helpVisible = true;
  helpBeforeMenu = true;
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

loadAppearanceManifest();
const loader = new GLTFLoader();
loadModel(currentModelFile);

async function loadAppearanceManifest() {
  try {
    const response = await fetch('./local/appearance-manifest.json', { cache: 'no-store' });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const manifest = await response.json();
    if (!Array.isArray(manifest.palettes) || !manifest.palettes.every((entry) => entry && typeof entry.name === 'string' && typeof entry.file === 'string')) {
      throw new Error('invalid appearance manifest');
    }
    appearanceManifest = manifest;
    paletteSelect.replaceChildren();
    addPaletteOption('Neutral', 'neutral');
    for (const [index, entry] of manifest.palettes.entries()) {
      addPaletteOption(entry.name, `palette:${index}`);
    }
    paletteSelection = 0;
    paletteSelect.value = 'neutral';
  } catch (error) {
    appearanceManifest = null;
  }
}

function paletteChoices() {
  const choices = [{ name: 'Neutral', value: 'neutral' }];
  if (appearanceManifest) {
    appearanceManifest.palettes.forEach((entry, index) => choices.push({ name: entry.name, value: `palette:${index}` }));
  }
  return choices;
}

async function reloadCurrentAppearance() {
  if (!model) return;
  if (paletteSelect.value === 'neutral') {
    applyNeutralAppearance(model);
    currentAppearance = null;
    modelStatus = `Loaded ${currentModelFile} — neutral (private palette appearance not selected)`;
    panel.textContent = formatStatus(currentModelFile, modelStatus);
    return;
  }
  const selected = paletteChoices()[paletteSelection];
  if (!selected || !appearanceManifest) return;
  const index = Number.parseInt(selected.value.split(':')[1], 10);
  const entry = appearanceManifest.palettes[index];
  try {
    const response = await fetch(`./local/${entry.file}`, { cache: 'no-store' });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const appearance = await response.json();
    applyAppearance(model, appearance);
    currentAppearance = appearance;
    modelStatus = `Loaded ${currentModelFile} — ${entry.name} (preliminary)`;
    panel.textContent = formatStatus(currentModelFile, modelStatus);
  } catch (error) {
    applyNeutralAppearance(model);
    modelStatus = `Loaded ${currentModelFile} — neutral; appearance fallback: ${error.message || error}`;
    panel.textContent = formatStatus(currentModelFile, modelStatus);
  }
}

function loadModel(file) {
  if (!MODEL_FILES.includes(file)) return;
  const requestId = ++loadRequestId;
  modelLoading = true;
  modelSelection = MODEL_FILES.indexOf(file);
  modelStatus = `Loading ${file}…`;
  modelSelect.value = file;
  panel.textContent = modelStatus;

  loader.load(
    `./${file}`,
    async (gltf) => {
      const nextModel = gltf.scene;
      if (requestId !== loadRequestId) {
        disposeObject(nextModel);
        return;
      }

      nextModel.updateWorldMatrix(true, true);
      const sourceBox = new THREE.Box3().setFromObject(nextModel);
      const sourceSize = sourceBox.getSize(new THREE.Vector3());
      const sourceCenter = sourceBox.getCenter(new THREE.Vector3());
      const sourceMaxDimension = Math.max(sourceSize.x, sourceSize.y, sourceSize.z);
      if (!Number.isFinite(sourceMaxDimension) || sourceMaxDimension <= 0) {
        modelLoading = false;
        modelStatus = `${file} has no visible-size geometry`;
        panel.textContent = modelStatus;
        disposeObject(nextModel);
        return;
      }

      const displayScale = 4 / sourceMaxDimension;
      nextModel.scale.setScalar(displayScale);
      nextModel.position.set(
        -sourceCenter.x * displayScale,
        -sourceBox.min.y * displayScale,
        -sourceCenter.z * displayScale,
      );
      nextModel.traverse((node) => {
        if (!node.isMesh) return;
        node.frustumCulled = true;
        if (!node.geometry.attributes.normal) node.geometry.computeVertexNormals();
        node.userData.viewerBaseMaterials = [makeDiagnosticMaterial()];
        node.userData.viewerNormalMaterials = [makeNormalMaterial()];
        node.material = node.userData.viewerBaseMaterials[0];
      });

      if (requestId !== loadRequestId) {
        disposeObject(nextModel);
        return;
      }
      if (model) {
        root.remove(model);
        disposeObject(model);
      }
      model = nextModel;
      currentModelFile = file;
      modelLoading = false;
      root.add(model);

      await reloadCurrentAppearance();
      updateMaterials();

      const size = new THREE.Box3().setFromObject(model).getSize(new THREE.Vector3());
      const appearanceMessage = modelStatus.includes(' — ') ? modelStatus.split(' — ').slice(1).join(' — ') : '';
      panel.textContent = formatStatus(file, modelStatus, sourceSize, size, sourceMaxDimension, displayScale, appearanceMessage);
      if (renderer.xr.isPresenting) closeMenusAfterLoad();
    },
    (event) => {
      if (requestId !== loadRequestId) return;
      if (event.total) {
        modelStatus = `Loading ${file}… ${Math.round(event.loaded / event.total * 100)}%`;
        panel.textContent = modelStatus;
      }
    },
    (error) => {
      if (requestId !== loadRequestId) return;
      modelLoading = false;
      modelStatus = `Could not load ${file}: ${error.message || error}`;
      panel.textContent = `${modelStatus}\nPrevious model remains loaded.`;
      modelSelect.value = currentModelFile;
    },
  );
}

function applyNeutralAppearance(object) {
  object.traverse((node) => {
    if (!node.isMesh) return;
    const material = makeDiagnosticMaterial();
    node.userData.viewerBaseMaterials = [material];
    node.userData.viewerNormalMaterials = [makeNormalMaterial()];
    node.material = diagnosticNormals ? node.userData.viewerNormalMaterials : node.userData.viewerBaseMaterials;
  });
}

function applyAppearance(object, appearance) {
  if (appearance.model !== objectModelID(currentModelFile) || !Array.isArray(appearance.primitives)) {
    throw new Error('incompatible appearance metadata');
  }
  const decoded = atob(appearance.palette_rgb6_base64 || '');
  if (decoded.length !== 768) throw new Error(`palette has ${decoded.length} bytes, expected 768`);
  const palette = Array.from({ length: 256 }, (_, index) => {
    const r6 = decoded.charCodeAt(index * 3);
    const g6 = decoded.charCodeAt(index * 3 + 1);
    const b6 = decoded.charCodeAt(index * 3 + 2);
    const color = new THREE.Color();
    color.setRGB(...[r6, g6, b6].map((v) => ((v << 2) | (v >> 4)) / 255), THREE.SRGBColorSpace);
    return new THREE.MeshBasicMaterial({ color, side: THREE.DoubleSide, wireframe });
  });
  const diagnostic = makeDiagnosticMaterial();
  const materials = [...palette, diagnostic];
  const normalMaterials = materials.map(() => makeNormalMaterial());
  const meshes = [];
  object.traverse((node) => { if (node.isMesh) meshes.push(node); });
  if (meshes.length !== 1) throw new Error(`expected one GLB mesh, found ${meshes.length}`);
  const mesh = meshes[0];
  const triangleCount = Math.floor((mesh.geometry.index?.count ?? 0) / 3);
  const result = buildAppearanceGroups(appearance.primitives, triangleCount);
  mesh.geometry.clearGroups();
  for (const group of result.groups) mesh.geometry.addGroup(group.start * 3, group.count * 3, group.materialIndex);
  mesh.userData.viewerBaseMaterials = materials;
  mesh.userData.viewerNormalMaterials = normalMaterials;
  mesh.material = diagnosticNormals ? normalMaterials : materials;
  return result;
}

function objectModelID(file) {
  return file.slice(0, -4);
}

function disposeObject(object) {
  object.traverse((node) => {
    if (!node.isMesh) return;
    node.geometry?.dispose();
    const materials = [
      ...(Array.isArray(node.material) ? node.material : [node.material]),
      ...(node.userData.viewerBaseMaterials || []),
      ...(node.userData.viewerNormalMaterials || []),
    ];
    for (const material of new Set(materials)) material?.dispose();
  });
}

function makeDiagnosticMaterial() {
  return new THREE.MeshStandardMaterial({
    color: 0x879aa8, metalness: 0, roughness: 0.78, flatShading: false,
    side: THREE.DoubleSide, wireframe,
  });
}

function makeNormalMaterial() {
  return new THREE.MeshNormalMaterial({ side: THREE.DoubleSide, wireframe });
}

function formatDimensions(value) {
  return `${value.x.toFixed(3)} × ${value.y.toFixed(3)} × ${value.z.toFixed(3)}`;
}

function formatStatus(file, modelStatus, sourceSize, size, sourceMaxDimension, displayScale, appearanceMessage = '') {
  return [
    `Aircraft model: ${file}${appearanceMessage ? ` — ${appearanceMessage}` : ''}`,
    ...(sourceSize ? [`Source extent: ${formatDimensions(sourceSize)} (source units)`] : []),
    ...(size ? [`Viewer extent: ${formatDimensions(size)} (normalized units)`] : []),
    ...(sourceMaxDimension ? [`Display scale: ${displayScale.toPrecision(4)}× (source max ${sourceMaxDimension.toPrecision(4)})`] : []),
    `WebXR API:     ${'xr' in navigator ? 'present' : 'not present'}`,
    'Desktop: drag = orbit, wheel = zoom',
    'Keys: N = normals  W = wireframe  B = grid',
  ].join('\n');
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

function setWireframe(enabled) {
  wireframe = enabled;
  updateMaterials();
  updateButton('wireframe', wireframe);
}
function setNormals(enabled) {
  diagnosticNormals = enabled;
  updateMaterials();
  updateButton('normals', diagnosticNormals);
}
function setGrid(enabled) { grid.visible = enabled; updateButton('grid', grid.visible); }
function updateButton(name, enabled) {
  const button = document.querySelector(`[data-toggle="${name}"]`);
  if (button) button.setAttribute('aria-pressed', String(enabled));
}

for (const button of document.querySelectorAll('[data-toggle]')) {
  button.addEventListener('click', () => {
    const name = button.dataset.toggle;
    const enabled = button.getAttribute('aria-pressed') !== 'true';
    if (name === 'normals') setNormals(enabled);
    if (name === 'wireframe') setWireframe(enabled);
    if (name === 'grid') setGrid(enabled);
  });
}
window.addEventListener('keydown', (event) => {
  const keyName = event.key.toLowerCase();
  if (keyName === 'n') setNormals(!diagnosticNormals);
  else if (keyName === 'w') setWireframe(!wireframe);
  else if (keyName === 'b') setGrid(!grid.visible);
});

function createXrHud() {
  const canvas = document.createElement('canvas');
  canvas.width = 1024;
  canvas.height = 768;
  const context = canvas.getContext('2d');
  const texture = new THREE.CanvasTexture(canvas);
  texture.colorSpace = THREE.SRGBColorSpace;
  const hud = new THREE.Mesh(new THREE.PlaneGeometry(1.55, 1.16), new THREE.MeshBasicMaterial({
    map: texture, transparent: true, depthTest: false, side: THREE.DoubleSide,
  }));
  hud.position.set(0, -0.22, -1.5);
  hud.renderOrder = 1000;
  hud.userData.draw = (lines) => {
    context.clearRect(0, 0, canvas.width, canvas.height);
    context.fillStyle = 'rgba(3, 10, 18, 0.88)';
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.strokeStyle = '#7cb5d3';
    context.lineWidth = 4;
    context.strokeRect(4, 4, canvas.width - 8, canvas.height - 8);
    context.font = '30px monospace';
    context.fillStyle = '#e6f4ff';
    lines.forEach((line, index) => context.fillText(line, 28, 48 + index * 39, 960));
    texture.needsUpdate = true;
  };
  return hud;
}

function updateFps(now) {
  fpsFrameCount += 1;
  const elapsed = now - fpsWindowStart;
  if (elapsed >= 500) {
    fps = Math.round(fpsFrameCount * 1000 / elapsed);
    fpsFrameCount = 0;
    fpsWindowStart = now;
  }
}

function readControllers() {
  const session = renderer.xr.getSession();
  if (!session) return [];
  const sources = [...session.inputSources].filter((source) => source.gamepad);
  const state = [];
  const menuOpen = modelMenuOpen || paletteMenuOpen;
  const lines = modelMenuOpen
    ? ['MODEL SELECT', 'Left stick: up/down to choose; trigger: load', 'Left grip: close model menu', 'Right grip: palette menu']
    : paletteMenuOpen
      ? ['PALETTE SELECT', 'Right stick: up/down to choose; trigger: apply', 'Right grip: close palette menu', 'Left grip: model menu']
      : ['QUEST INPUT TEST', 'Right stick: roll / pitch', 'Left stick: yaw / collective', 'A/X: reset  B: help  Y: grid', 'Left grip: model menu  Right grip: palette menu'];
  if (sources.length === 0) {
    lines.push('No gamepad input sources detected');
    drawHud(lines);
    return [];
  }

  let leftStickY = 0;
  let rightStickY = 0;
  for (const source of sources) {
    const hand = source.handedness || 'unknown';
    const gamepad = source.gamepad;
    const axes = gamepad.axes;
    const axisStart = axes.length >= 4 ? axes.length - 2 : 0;
    const stickX = axes[axisStart] ?? 0;
    const stickY = axes[axisStart + 1] ?? 0;
    const buttons = gamepad.buttons;
    const previous = previousButtons.get(hand) || {};
    const pressed = (index) => Boolean(buttons[index]?.pressed);
    const rising = (index) => pressed(index) && !previous[index];
    const buttonText = buttons.map((button, index) => `${index}:${button.pressed ? 'P' : '-'}${button.touched ? 'T' : '-'}=${(button.value ?? 0).toFixed(2)}`).join(' ');
    lines.push(`${hand}: ${gamepad.mapping || 'unmapped'} stick ${stickX.toFixed(2)}, ${stickY.toFixed(2)}`);
    lines.push(`buttons P/T=value: ${buttonText || '(none)'}`);
    state.push({ hand, stickX: deadZone(stickX), stickY: deadZone(stickY), trigger: buttons[0]?.value ?? 0, grip: buttons[1]?.value ?? 0 });
    if (hand === 'left') leftStickY = deadZone(stickY);
    if (hand === 'right') rightStickY = deadZone(stickY);
    if (rising(4)) resetAircraft();
    if (hand === 'right' && rising(5)) toggleHelp();
    if (hand === 'left' && rising(5)) setGrid(!grid.visible);
    if (hand === 'left' && rising(1)) {
      if (modelMenuOpen) closeModelMenu(); else openModelMenu();
    }
    if (hand === 'right' && rising(1)) {
      if (paletteMenuOpen) closePaletteMenu(); else openPaletteMenu();
    }
    if (modelMenuOpen && hand === 'left' && rising(0)) loadModel(MODEL_FILES[modelSelection]);
    if (paletteMenuOpen && hand === 'right' && rising(0)) applyPaletteSelection();
    previousButtons.set(hand, Object.fromEntries(buttons.map((button, index) => [index, Boolean(button.pressed)])));
  }
  if (modelMenuOpen && Math.abs(leftStickY) > 0.55) {
    const now = performance.now();
    if (now - lastMenuNavigation > 260) {
      modelSelection = (modelSelection + (leftStickY < 0 ? -1 : 1) + MODEL_FILES.length) % MODEL_FILES.length;
      lastMenuNavigation = now;
    }
  }
  if (paletteMenuOpen && Math.abs(rightStickY) > 0.55) {
    const now = performance.now();
    if (now - lastMenuNavigation > 260) {
      const choices = paletteChoices();
      paletteSelection = (paletteSelection + (rightStickY < 0 ? -1 : 1) + choices.length) % choices.length;
      lastMenuNavigation = now;
    }
  }
  drawHud(lines);
  return state;
}

function drawHud(lines) {
  if (modelMenuOpen) {
    lines.push('', 'MODELS');
    MODEL_FILES.forEach((file, index) => lines.push(`${index === modelSelection ? '>' : ' '} ${file}${file === currentModelFile ? '  (loaded)' : ''}`));
  } else if (paletteMenuOpen) {
    lines.push('', 'PALETTES');
    paletteChoices().forEach((entry, index) => lines.push(`${index === paletteSelection ? '>' : ' '} ${entry.name}`));
  } else {
    lines.push(`Current model: ${currentModelFile}`);
    const currentPalette = paletteChoices()[paletteSelection]?.name || 'Neutral';
    lines.push(`Current palette: ${currentPalette}`);
  }
  if (modelLoading || modelStatus.startsWith('Could not')) lines.push(modelStatus);
  if (!modelMenuOpen && !paletteMenuOpen) {
    lines.push('P=pressed T=capacitive touch; value=analog amount');
    lines.push('Left grip: models  Right grip: palettes');
  }
  lines.push(`Render loop: ${fps} FPS`);
  xrHud.userData.draw(lines.slice(0, 18));
}

function openModelMenu() {
  helpBeforeMenu = helpVisible;
  modelMenuOpen = true;
  paletteMenuOpen = false;
  modelSelection = Math.max(0, MODEL_FILES.indexOf(currentModelFile));
  xrHud.visible = true;
}
function closeModelMenu() { modelMenuOpen = false; xrHud.visible = helpVisible; }
function openPaletteMenu() {
  helpBeforeMenu = helpVisible;
  paletteMenuOpen = true;
  modelMenuOpen = false;
  xrHud.visible = true;
}
function closePaletteMenu() { paletteMenuOpen = false; xrHud.visible = helpVisible; }
function closeMenusAfterLoad() { modelMenuOpen = false; paletteMenuOpen = false; xrHud.visible = helpVisible; }
function applyPaletteSelection() {
  const choices = paletteChoices();
  const choice = choices[paletteSelection] || choices[0];
  paletteSelect.value = choice.value;
  paletteSelection = Math.max(0, choices.indexOf(choice));
  reloadCurrentAppearance();
  closePaletteMenu();
}
function toggleHelp() { helpVisible = !helpVisible; if (!modelMenuOpen && !paletteMenuOpen) xrHud.visible = helpVisible; }
function deadZone(value, threshold = 0.12) { return Math.abs(value) < threshold ? 0 : value; }
function resetAircraft() { root.position.set(0, 0, -6); root.rotation.set(0, 0, 0); }
function updateAircraftControls(controllerState, deltaSeconds) {
  const left = controllerState.find((controller) => controller.hand === 'left');
  const right = controllerState.find((controller) => controller.hand === 'right');
  const dt = Math.min(deltaSeconds, 0.05);
  if (right) {
    root.rotation.z = THREE.MathUtils.clamp(root.rotation.z - right.stickX * dt * 0.9, -0.8, 0.8);
    root.rotation.x = THREE.MathUtils.clamp(root.rotation.x + right.stickY * dt * 0.7, -0.8, 0.8);
  }
  if (left) {
    root.rotation.y -= left.stickX * dt * 0.7;
    root.position.y = THREE.MathUtils.clamp(root.position.y - left.stickY * dt * 1.2, -2, 4);
  }
}

window.addEventListener('resize', () => {
  camera.aspect = window.innerWidth / window.innerHeight;
  camera.updateProjectionMatrix();
  renderer.setSize(window.innerWidth, window.innerHeight);
});
const clock = new THREE.Clock();
renderer.setAnimationLoop((timestamp) => {
  const now = Number.isFinite(timestamp) ? timestamp : performance.now();
  updateFps(now);
  const deltaSeconds = clock.getDelta();
  if (renderer.xr.isPresenting) {
    const controllerState = readControllers();
    if (!modelMenuOpen && !paletteMenuOpen) updateAircraftControls(controllerState, deltaSeconds);
  } else controls.update();
  renderer.render(scene, camera);
});
