// The light effects, with WebGL 2: lights that are stopped by the rock, a glow around
// what shines, fog and a tone curve. Without WebGL 2 the same picture is shown with none of them.
//
// The views draw three layers of 960 x 540 pixels: the colours (albedo), what shines
// (emissive) and what stops the light (occlusion, at a quarter of the size). This turns
// them into the picture on the screen.

'use strict';

const MAX_LIGHTS = 64;

const VERTEX_SHADER = `#version 300 es
in vec2 corner;
out vec2 uv;
void main() {
  uv = corner * 0.5 + 0.5;
  gl_Position = vec4(corner, 0.0, 1.0);
}`;

// Adds up the lights at each point of a small picture: each is stopped by the occlusion on
// the way, which is sampled nine times from a point of the ray that is shifted a little by
// noise. The second output is the mean direction the light comes from, for the relief.
const LIGHT_SHADER = `#version 300 es
precision highp float;
in vec2 uv;
layout(location = 0) out vec4 light;
layout(location = 1) out vec4 direction;
uniform sampler2D occlusion;
uniform vec4 lights[${MAX_LIGHTS}];   // x, y, radius, intensity
uniform vec3 colors[${MAX_LIGHTS}];
uniform int count;
void main() {
  vec2 point = vec2(uv.x, 1.0 - uv.y) * vec2(960.0, 540.0);
  vec3 sum = vec3(0.0);
  vec2 towards = vec2(0.0);
  float jitter = fract(sin(dot(gl_FragCoord.xy, vec2(12.9, 78.2))) * 43758.5);
  for (int i = 0; i < count; i++) {
    vec2 d = lights[i].xy - point;
    float dist = length(d);
    float radius = lights[i].z;
    if (dist > radius) continue;
    float falloff = 1.0 - dist / radius;
    falloff = falloff * falloff * lights[i].w;
    float unblocked = 1.0;
    for (int k = 0; k < 9; k++) {
      vec2 w = point + d * (float(k) + jitter) / 9.0;
      unblocked *= 1.0 - 0.36 * texture(occlusion, w / vec2(960.0, 540.0)).r;
    }
    vec3 c = colors[i] * falloff * (unblocked + 0.03);
    sum += c;
    towards += d / (dist + 8.0) * dot(c, vec3(0.33));
  }
  light = vec4(sum * 0.25, 1.0);
  direction = vec4(towards * 0.25 + 0.5, 0.0, 1.0);
}`;

// A blur in one direction, for the glow.
const BLUR_SHADER = `#version 300 es
precision highp float;
in vec2 uv;
out vec4 color;
uniform sampler2D source;
uniform vec2 offset;
void main() {
  vec3 sum = vec3(0.0);
  float weight = 0.0;
  for (int i = -7; i <= 7; i++) {
    float g = exp(-float(i * i) / 18.0);
    sum += texture(source, uv + offset * float(i)).rgb * g;
    weight += g;
  }
  color = vec4(sum / weight, 1.0);
}`;

// The last step: the colours, lit by the lights with a little relief, the emissive layer,
// the glow, the fog in the shafts, the daylight above ground, a tone curve and a vignette.
const COMPOSE_SHADER = `#version 300 es
precision highp float;
in vec2 uv;
out vec4 color;
uniform sampler2D albedo, emissive, lit, direction, occlusion, glow1, glow2;
uniform float camera, ambient, time;
uniform vec2 resolution;
float hash(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
float valueNoise(vec2 p) {
  vec2 i = floor(p), f = fract(p);
  f = f * f * (3.0 - 2.0 * f);
  return mix(mix(hash(i), hash(i + vec2(1, 0)), f.x), mix(hash(i + vec2(0, 1)), hash(i + vec2(1, 1)), f.x), f.y);
}
float luma(vec2 p) { return dot(texture(albedo, p).rgb, vec3(0.3, 0.6, 0.1)); }
void main() {
  vec2 size = vec2(960.0, 540.0);
  vec2 p = vec2(uv.x, 1.0 - uv.y) * size;
  // A pixel of the picture is a block of pixels of the screen, with the edge blended.
  vec2 scale = resolution / size;
  vec2 fraction = fract(p);
  vec2 at = (floor(p) + 0.5 + (clamp((fraction - 0.5) * scale + 0.5, 0.0, 1.0) - 0.5)) / size;
  vec3 base = pow(texture(albedo, at).rgb, vec3(1.6));
  vec3 shine = pow(texture(emissive, at).rgb, vec3(1.4));
  // The relief: the slope of the brightness against the direction of the light.
  vec2 texel = 1.0 / size;
  vec2 centre = (floor(p) + 0.5) / size;
  vec2 slope = vec2(luma(centre - vec2(texel.x, 0.0)) - luma(centre + vec2(texel.x, 0.0)),
                    luma(centre - vec2(0.0, texel.y)) - luma(centre + vec2(0.0, texel.y))) * 2.6;
  vec2 lv = vec2(uv);
  vec3 light = texture(lit, lv).rgb * 4.0;
  vec2 towards = (texture(direction, lv).xy - 0.5) * 4.0;
  float strength = max(dot(light, vec3(0.33)), 0.02);
  float relief = clamp(0.85 + dot(slope, towards / strength) * 1.5, 0.15, 2.2);
  // Daylight above ground, and the dark below.
  float depth = p.y + camera;
  float sky = 1.0 - smoothstep(-6.0, 2.0, depth);
  float deep = 1.0 - smoothstep(0.0, 230.0, depth);
  vec3 ambientLight = mix(vec3(0.17, 0.2, 0.36), vec3(0.75, 0.68, 0.8), deep * 0.6);
  ambientLight = mix(ambientLight, vec3(1.15), max(sky, ambient));
  vec2 flipped = vec2(uv.x, 1.0 - uv.y); // the layers come from canvases, upside down
  float unblocked = 1.0 - texture(occlusion, flipped).r;
  float fog = valueNoise(vec2(p.x * 0.018 + time * 0.05, depth * 0.022 - time * 0.09)) * 0.6 +
              valueNoise(vec2(p.x * 0.06 - time * 0.1, depth * 0.05 - time * 0.16)) * 0.4;
  light *= 1.0 - 0.88 * sky;
  light /= 1.0 + 0.42 * dot(light, vec3(0.33));
  vec3 x = base * (ambientLight + light * relief * 2.1) + shine * 1.15 +
           (texture(glow1, flipped).rgb * 0.75 + texture(glow2, flipped).rgb * 0.95) * mix(1.0, 0.55, ambient) +
           light * fog * unblocked * 0.075 * (1.0 - sky);
  x = (x * (2.51 * x + 0.03)) / (x * (2.43 * x + 0.59) + 0.14);
  x = pow(clamp(x, 0.0, 1.0), vec3(1.0 / 1.55));
  vec2 z = uv - 0.5;
  x *= 1.0 - dot(z, z) * 0.62 * (1.0 - ambient * 0.7);
  x += (hash(gl_FragCoord.xy + time) - 0.5) / 160.0;
  color = vec4(x, 1.0);
}`;

class LightPipeline {
  // Makes the pipeline for a canvas, or throws when there is no WebGL 2.
  constructor(canvas) {
    const gl = canvas.getContext('webgl2', { antialias: false, alpha: false });
    if (!gl) throw new Error('no WebGL 2');
    this.gl = gl;
    this.canvas = canvas;
    const halfFloat = gl.getExtension('EXT_color_buffer_float');
    gl.getExtension('OES_texture_float_linear');
    this.format = halfFloat ? [gl.RGBA16F, gl.HALF_FLOAT] : [gl.RGBA8, gl.UNSIGNED_BYTE];

    const triangle = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, triangle);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);

    this.programs = { light: this.compile(LIGHT_SHADER), blur: this.compile(BLUR_SHADER), compose: this.compile(COMPOSE_SHADER) };
    this.layers = [0, 1, 2].map(() => this.texture());
    this.lightTarget = this.target(480, 270, 2);
    this.blurTargets = [[320, 180], [320, 180], [120, 68], [120, 68]].map(([w, h]) => this.target(w, h, 1));
    this.lightData = new Float32Array(MAX_LIGHTS * 4);
    this.colorData = new Float32Array(MAX_LIGHTS * 3);
  }

  compile(fragmentSource) {
    const gl = this.gl;
    const program = gl.createProgram();
    for (const [type, source] of [[gl.VERTEX_SHADER, VERTEX_SHADER], [gl.FRAGMENT_SHADER, fragmentSource]]) {
      const shader = gl.createShader(type);
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(shader));
      gl.attachShader(program, shader);
    }
    gl.bindAttribLocation(program, 0, 'corner');
    gl.linkProgram(program);
    const locations = {};
    return { program, uniform: (name) => locations[name] ?? (locations[name] = gl.getUniformLocation(program, name)) };
  }

  texture() {
    const gl = this.gl;
    const texture = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, texture);
    for (const [name, value] of [[gl.TEXTURE_MIN_FILTER, gl.LINEAR], [gl.TEXTURE_MAG_FILTER, gl.LINEAR], [gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE]]) {
      gl.texParameteri(gl.TEXTURE_2D, name, value);
    }
    return texture;
  }

  // A framebuffer with a number of textures to draw to.
  target(width, height, count) {
    const gl = this.gl;
    const framebuffer = gl.createFramebuffer();
    const textures = [];
    gl.bindFramebuffer(gl.FRAMEBUFFER, framebuffer);
    for (let i = 0; i < count; i++) {
      textures.push(this.texture());
      gl.texImage2D(gl.TEXTURE_2D, 0, this.format[0], width, height, 0, gl.RGBA, this.format[1], null);
      gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0 + i, gl.TEXTURE_2D, textures[i], 0);
    }
    gl.drawBuffers(textures.map((_, i) => gl.COLOR_ATTACHMENT0 + i));
    return { framebuffer, textures, width, height };
  }

  // Starts a pass: the program, where it draws (a target, or the screen when null) and its textures.
  begin(program, target, textures) {
    const gl = this.gl;
    gl.useProgram(program.program);
    gl.bindFramebuffer(gl.FRAMEBUFFER, target ? target.framebuffer : null);
    gl.viewport(0, 0, target ? target.width : this.canvas.width, target ? target.height : this.canvas.height);
    Object.entries(textures).forEach(([name, texture], unit) => {
      gl.activeTexture(gl.TEXTURE0 + unit);
      gl.bindTexture(gl.TEXTURE_2D, texture);
      gl.uniform1i(program.uniform(name), unit);
    });
  }

  draw() {
    this.gl.drawArrays(this.gl.TRIANGLES, 0, 3);
  }

  // Draws a picture on the screen from the three layers and the lights. The camera is the
  // depth of the top of the picture, for the daylight and the fog; the ambient light is 0 in the mine, 1 for the whole section.
  frame(layers, lights, camera, ambient, time) {
    const gl = this.gl;
    [layers.albedo, layers.emissive, layers.occlusion].forEach((canvas, i) => {
      gl.activeTexture(gl.TEXTURE0);
      gl.bindTexture(gl.TEXTURE_2D, this.layers[i]);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, canvas);
    });
    const used = lights.slice(0, MAX_LIGHTS);
    this.lightData.fill(0);
    this.colorData.fill(0);
    used.forEach((l, i) => {
      this.lightData.set([l.x, l.y, l.radius, l.intensity], i * 4);
      this.colorData.set(l.color.map((v) => (v / 255) ** 1.5), i * 3);
    });
    this.begin(this.programs.light, this.lightTarget, { occlusion: this.layers[2] });
    gl.uniform4fv(this.programs.light.uniform('lights'), this.lightData);
    gl.uniform3fv(this.programs.light.uniform('colors'), this.colorData);
    gl.uniform1i(this.programs.light.uniform('count'), used.length);
    this.draw();

    const blur = (source, target, dx, dy) => {
      this.begin(this.programs.blur, target, { source });
      gl.uniform2f(this.programs.blur.uniform('offset'), dx, dy);
      this.draw();
    };
    blur(this.layers[1], this.blurTargets[0], 1 / 480, 0);
    blur(this.blurTargets[0].textures[0], this.blurTargets[1], 0, 1 / 270);
    blur(this.blurTargets[1].textures[0], this.blurTargets[2], 1 / 130, 0);
    blur(this.blurTargets[2].textures[0], this.blurTargets[3], 0, 1 / 74);

    const compose = this.programs.compose;
    this.begin(compose, null, {
      albedo: this.layers[0], emissive: this.layers[1], lit: this.lightTarget.textures[0], direction: this.lightTarget.textures[1],
      occlusion: this.layers[2], glow1: this.blurTargets[1].textures[0], glow2: this.blurTargets[3].textures[0],
    });
    gl.uniform1f(compose.uniform('camera'), camera);
    gl.uniform1f(compose.uniform('ambient'), ambient);
    gl.uniform1f(compose.uniform('time'), time);
    gl.uniform2f(compose.uniform('resolution'), this.canvas.width, this.canvas.height);
    this.draw();
  }
}

// The picture with no light effects: the colours, as they are.
function drawPlain(canvas, layers) {
  const ctx = canvas.getContext('2d');
  if (canvas.width !== VIEW_WIDTH || canvas.height !== VIEW_HEIGHT) {
    canvas.width = VIEW_WIDTH;
    canvas.height = VIEW_HEIGHT;
  }
  ctx.drawImage(layers.albedo, 0, 0);
}
