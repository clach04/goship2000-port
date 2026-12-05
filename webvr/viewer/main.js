import * as THREE from 'three';
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js';
import { OrbitControls } from 'three/addons/controls/OrbitControls.js';
import { VRButton } from 'three/addons/webxr/VRButton.js';

const panel = document.querySelector('#panel');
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
const key = new THREE.DirectionalLight(0xffffff, 2.1);
key.position.set(6, 10, 8);
scene.add(key);

const grid = new THREE.GridHelper(40, 40, 0x4c829e, 0x20323d);
scene.add(grid);

const root = new THREE.Group();
root.name = 'Aircraft-0-Apache';
scene.add(root);

let model = null;
let diagnosticNormals = false;
let wireframe = false;
let xrStatus = 'Enter VR to read controllers';
const previousButtons = new Map();

const xrHud = createXrHud();
camera.add(xrHud);
xrHud.visible = false;

const xrButton = VRButton.createButton(renderer);
xrButton.id = 'xr-button';
document.body.appendChild(xrButton);

renderer.xr.addEventListener('sessionstart', () => {
  // The viewer's origin is the user's head position. Move the test model ahead
  // so the first view is not inside the aircraft geometry.
  root.position.set(0, 0, -6);
  root.rotation.set(0, 0, 0);
  xrHud.visible = true;
  previousButtons.clear();
});
renderer.xr.addEventListener('sessionend', () => {
  root.position.set(0, 0, 0);
  root.rotation.set(0, 0, 0);
  xrHud.visible = false;
  previousButtons.clear();
});

const loader = new GLTFLoader();
loader.load(
  './009.glb',
  (gltf) => {
    model = gltf.scene;
    root.add(model);

    model.updateWorldMatrix(true, true);
    const sourceBox = new THREE.Box3().setFromObject(model);
    const sourceSize = sourceBox.getSize(new THREE.Vector3());
    const sourceCenter = sourceBox.getCenter(new THREE.Vector3());
    const sourceMaxDimension = Math.max(sourceSize.x, sourceSize.y, sourceSize.z);

    if (!Number.isFinite(sourceMaxDimension) || sourceMaxDimension <= 0) {
      panel.textContent = '009.glb loaded, but it contains no visible-size geometry.';
      return;
    }

    // Normalize source units for inspection; this is not a real-world scale.
    const displayScale = 4 / sourceMaxDimension;
    model.scale.setScalar(displayScale);
    model.position.set(
      -sourceCenter.x * displayScale,
      -sourceBox.min.y * displayScale,
      -sourceCenter.z * displayScale,
    );

    model.traverse((node) => {
      if (!node.isMesh) return;
      node.frustumCulled = true;
      if (!node.geometry.attributes.normal) node.geometry.computeVertexNormals();

      const originals = Array.isArray(node.material) ? node.material : [node.material];
      node.userData.viewerBaseMaterials = originals.map(() => makeDiagnosticMaterial());
      node.userData.viewerNormalMaterials = originals.map(() => new THREE.MeshNormalMaterial({
        side: THREE.DoubleSide,
        wireframe,
      }));
      node.material = originals.length === 1
        ? node.userData.viewerBaseMaterials[0]
        : node.userData.viewerBaseMaterials;
    });

    root.updateWorldMatrix(true, true);
    const box = new THREE.Box3().setFromObject(root);
    const size = box.getSize(new THREE.Vector3());
    controls.target.set(0, size.y * 0.5, 0);

    const maxDimension = Math.max(size.x, size.y, size.z);
    const cameraDistance = Math.max(8, maxDimension * 2.4);
    camera.position.set(cameraDistance, cameraDistance * 0.45, cameraDistance);
    camera.near = Math.max(0.001, maxDimension / 1000);
    camera.far = Math.max(100, maxDimension * 20);
    camera.updateProjectionMatrix();
    controls.update();

    panel.textContent = formatStatus({ sourceSize, size, sourceMaxDimension, displayScale });
  },
  (event) => {
    if (event.total) panel.textContent = `Loading Apache… ${Math.round(event.loaded / event.total * 100)}%`;
  },
  (error) => {
    panel.textContent = `Could not load ./009.glb\n${error.message || error}\nSee webvr/viewer/README.md`;
  },
);

function makeDiagnosticMaterial() {
  return new THREE.MeshStandardMaterial({
    color: 0x879aa8,
    metalness: 0,
    roughness: 0.78,
    flatShading: false,
    side: THREE.DoubleSide,
  });
}

function formatStatus({ sourceSize, size, sourceMaxDimension, displayScale }) {
  const dimensions = (value) => `${value.x.toFixed(3)} × ${value.y.toFixed(3)} × ${value.z.toFixed(3)}`;
  return [
    'Aircraft 0: APACHE',
    'Model 009 / AH-64A Apache',
    `Source extent: ${dimensions(sourceSize)} (source units)`,
    `Viewer extent: ${dimensions(size)} (normalized units)`,
    `Display scale: ${displayScale.toPrecision(4)}× (source max ${sourceMaxDimension.toPrecision(4)})`,
    `WebXR API:     ${'xr' in navigator ? 'present' : 'not present'}`,
    'Desktop: drag = orbit, wheel = zoom',
    'Keys: N = normals  W = wireframe  B = grid',
  ].join('\n');
}

function updateMaterials() {
  if (!model) return;
  model.traverse((node) => {
    if (!node.isMesh || !node.userData.viewerBaseMaterials) return;
    const materials = diagnosticNormals
      ? node.userData.viewerNormalMaterials
      : node.userData.viewerBaseMaterials;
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

function setGrid(enabled) {
  grid.visible = enabled;
  updateButton('grid', grid.visible);
}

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
  canvas.height = 512;
  const context = canvas.getContext('2d');
  const texture = new THREE.CanvasTexture(canvas);
  texture.colorSpace = THREE.SRGBColorSpace;
  const material = new THREE.MeshBasicMaterial({
    map: texture,
    transparent: true,
    depthTest: false,
    side: THREE.DoubleSide,
  });
  const hud = new THREE.Mesh(new THREE.PlaneGeometry(1.45, 0.725), material);
  hud.position.set(0, -0.18, -1.35);
  hud.renderOrder = 1000;
  hud.userData.draw = (lines) => {
    context.clearRect(0, 0, canvas.width, canvas.height);
    context.fillStyle = 'rgba(3, 10, 18, 0.84)';
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.strokeStyle = '#7cb5d3';
    context.lineWidth = 4;
    context.strokeRect(4, 4, canvas.width - 8, canvas.height - 8);
    context.font = '32px monospace';
    context.fillStyle = '#e6f4ff';
    lines.forEach((line, index) => context.fillText(line, 28, 48 + index * 42, 960));
    texture.needsUpdate = true;
  };
  return hud;
}

function readControllers() {
  const session = renderer.xr.getSession();
  if (!session) return [];

  const lines = ['QUEST INPUT TEST', 'Right stick: roll / pitch', 'Left stick: yaw / collective', 'A/X: reset aircraft  B/Y: grid'];
  const sources = [...session.inputSources].filter((source) => source.gamepad);

  if (sources.length === 0) {
    lines.push('No gamepad input sources detected');
    xrHud.userData.draw(lines);
    xrStatus = 'Waiting for Quest controllers';
    return [];
  }

  const state = [];
  for (const source of sources) {
    const hand = source.handedness || 'unknown';
    const gamepad = source.gamepad;
    const axes = gamepad.axes;
    // xr-standard commonly places the thumbstick on axes 2/3 when the
    // touchpad axes are also represented; controllers with two axes use 0/1.
    const axisStart = axes.length >= 4 ? axes.length - 2 : 0;
    const stickX = axes[axisStart] ?? 0;
    const stickY = axes[axisStart + 1] ?? 0;
    const buttons = gamepad.buttons;
    const buttonText = buttons.map((button, index) => {
      const flags = `${button.pressed ? 'P' : '-'}${button.touched ? 'T' : '-'}`;
      return `${index}:${flags}`;
    }).join(' ');

    lines.push(`${hand}: ${gamepad.mapping || 'unmapped'} stick ${stickX.toFixed(2)}, ${stickY.toFixed(2)}`);
    lines.push(`buttons P=pressed T=thumb-touch: ${buttonText || '(none)'}`);
    state.push({ hand, stickX: deadZone(stickX), stickY: deadZone(stickY), buttons });

    const faceButton = buttons[4]; // A on right / X on left for xr-standard.
    const toggleButton = buttons[5]; // B on right / Y on left for xr-standard.
    const previous = previousButtons.get(hand) || { reset: false, grid: false };
    const resetPressed = Boolean(faceButton?.pressed);
    const gridPressed = Boolean(toggleButton?.pressed);
    if (resetPressed && !previous.reset) resetAircraft();
    if (gridPressed && !previous.grid) setGrid(!grid.visible);
    previousButtons.set(hand, { reset: resetPressed, grid: gridPressed });
  }

  lines.push('T means capacitive touch; P means actively pressed.');
  xrHud.userData.draw(lines.slice(0, 10));
  xrStatus = `${sources.length} controller(s); thumb touch is reported per button`;
  return state;
}

function deadZone(value, threshold = 0.12) {
  return Math.abs(value) < threshold ? 0 : value;
}

function resetAircraft() {
  root.position.set(0, 0, -6);
  root.rotation.set(0, 0, 0);
}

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
renderer.setAnimationLoop(() => {
  const deltaSeconds = clock.getDelta();
  if (renderer.xr.isPresenting) {
    updateAircraftControls(readControllers(), deltaSeconds);
  } else {
    controls.update();
  }
  renderer.render(scene, camera);
});
