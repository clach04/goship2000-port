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
renderer.setAnimationLoop(render);
document.body.appendChild(renderer.domElement);

const scene = new THREE.Scene();
scene.background = new THREE.Color(0x081018);

const camera = new THREE.PerspectiveCamera(55, window.innerWidth / window.innerHeight, 0.05, 1000);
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

const wireMat = new THREE.MeshBasicMaterial({
  color: 0x82d6ff,
  wireframe: true,
  transparent: true,
  opacity: 0.55,
});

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

    // Center the model horizontally and place its lower extent at ground level.
    model.position.sub(sourceCenter);
    model.position.y -= sourceBox.min.y;

    model.traverse((node) => {
      if (!node.isMesh) return;
      node.frustumCulled = true;

      if (!node.geometry.attributes.normal) {
        node.geometry.computeVertexNormals();
      }

      if (Array.isArray(node.material)) {
        node.material = node.material.map((original) => makeDiagnosticMaterial(original));
      } else {
        node.material = makeDiagnosticMaterial(node.material);
      }
    });

    root.updateWorldMatrix(true, true);
    const box = new THREE.Box3().setFromObject(root);
    const size = box.getSize(new THREE.Vector3());
    controls.target.set(0, size.y * 0.5, 0);
    controls.update();

    const maxDimension = Math.max(size.x, size.y, size.z);
    const cameraDistance = Math.max(12, maxDimension * 2.4);
    camera.position.set(cameraDistance, cameraDistance * 0.45, cameraDistance);
    controls.update();

    panel.textContent = formatStatus({ sourceSize, size, box });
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

function makeDiagnosticMaterial(original) {
  const material = new THREE.MeshStandardMaterial({
    color: 0x879aa8,
    metalness: 0,
    roughness: 0.78,
    flatShading: false,
    side: THREE.DoubleSide,
  });

  if (original?.name) {
    material.name = `diagnostic-${original.name}`;
  }
  return material;
}

function formatStatus({ sourceSize, size, box }) {
  const dimensions = (value) => `${value.x.toFixed(3)} × ${value.y.toFixed(3)} × ${value.z.toFixed(3)} m`;
  const xrSupport = 'xr' in navigator;
  return [
    'Aircraft 0: APACHE',
    'Model 009 / AH-64A Apache',
    `Source extent: ${dimensions(sourceSize)}`,
    `Scene extent:  ${dimensions(size)}`,
    `Box center:    ${box.getCenter(new THREE.Vector3()).toArray().map(v => v.toFixed(3)).join(', ')}`,
    `WebXR API:     ${xrSupport ? 'present' : 'not present'}`,
    'Controls: drag = orbit, wheel = zoom',
    'Keys: N = normals  W = wireframe  B = grid',
  ].join('\n');
}

function setWireframe(enabled) {
  wireframe = enabled;
  if (!model) return;
  model.traverse((node) => {
    if (!node.isMesh) return;
    const materials = Array.isArray(node.material) ? node.material : [node.material];
    for (const material of materials) material.wireframe = enabled;
  });
}

function setGrid(enabled) {
  grid.visible = enabled;
}

window.addEventListener('keydown', (event) => {
  if (event.key.toLower === 'n') {
    diagnosticNormals = !diagnosticNormals;
    if (model) {
      model.traverse((node) => {
        if (!node.isMesh) return;
        const materials = Array.isArray(node.material) ? node.material : [node.material];
        for (const material of materials) {
          if (diagnosticNormals && node.geometry.attributes.normal) {
            material.normalScale = new THREE.Vector2(1, 1);
          }
        }
      });
    }
  } else if (event.key.toLower === 'w') {
    setWireframe(!wireframe);
  } else if (event.key.toLower === 'b') {
    setGrid(!grid.visible);
  }
});

window.addEventListener('resize', () => {
  camera.aspect = window.innerWidth / window.innerHeight;
  camera.updateProjectionMatrix();
  renderer.setSize(window.innerWidth, window.innerHeight);
});

function render() {
  if (!renderer.xr.isPresenting) {
    controls.update();
  }
  renderer.render(scene, camera);
}
