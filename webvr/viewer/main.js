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

const xrButton = VRButton.createButton(renderer);
xrButton.id = 'xr-button';
document.body.appendChild(xrButton);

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

    // GLB source units are not guaranteed to be metres. Normalize the model to
    // a four-unit extent for a useful first-look viewer, then center it on grid.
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
    if (event.total) {
      panel.textContent = `Loading Apache… ${Math.round(event.loaded / event.total * 100)}%`;
    }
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
  const xrSupport = 'xr' in navigator;
  return [
    'Aircraft 0: APACHE',
    'Model 009 / AH-64A Apache',
    `Source extent: ${dimensions(sourceSize)} (source units)`,
    `Viewer extent: ${dimensions(size)} (normalized units)`,
    `Display scale: ${displayScale.toPrecision(4)}× (source max ${sourceMaxDimension.toPrecision(4)})`,
    `WebXR API:     ${xrSupport ? 'present' : 'not present'}`,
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

window.addEventListener('resize', () => {
  camera.aspect = window.innerWidth / window.innerHeight;
  camera.updateProjectionMatrix();
  renderer.setSize(window.innerWidth, window.innerHeight);
});

function render() {
  if (!renderer.xr.isPresenting) controls.update();
  renderer.render(scene, camera);
}

renderer.setAnimationLoop(render);
