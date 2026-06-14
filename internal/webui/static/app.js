const roomInput = document.getElementById("room");
const nicknameInput = document.getElementById("nickname");
const sourceSelect = document.getElementById("source");
const connectButton = document.getElementById("connect");
const disconnectButton = document.getElementById("disconnect");
const copyLinkButton = document.getElementById("copy-link");
const clearLogButton = document.getElementById("clear-log");
const shareLink = document.getElementById("share-link");
const clientIdLabel = document.getElementById("client-id");
const wsStatusLabel = document.getElementById("ws-status");
const rtcStatusLabel = document.getElementById("rtc-status");
const peerStatusLabel = document.getElementById("peer-status");
const localSourceLabel = document.getElementById("local-source");
const logElement = document.getElementById("log");
const localVideo = document.getElementById("local-video");
const remoteVideo = document.getElementById("remote-video");

const state = {
  roomId: "",
  nickname: "",
  clientId: randomId("client"),
  socket: null,
  peerConnection: null,
  localStream: null,
  remoteStream: new MediaStream(),
  demoTimer: null,
  pendingMessages: [],
  peerId: "",
  initiator: false,
  connected: false,
  source: "demo",
  demoRunning: false,
  demoFrame: 0,
  demoAnimationId: 0,
};

const savedRoom = localStorage.getItem("video-call.room") || "demo";
const savedNickname = localStorage.getItem("video-call.nickname") || defaultNickname();
const params = new URLSearchParams(window.location.search);

roomInput.value = params.get("room") || savedRoom;
nicknameInput.value = params.get("name") || savedNickname;
sourceSelect.value = params.get("source") || "demo";
clientIdLabel.textContent = state.clientId;
remoteVideo.srcObject = state.remoteStream;
updateShareLink();
setStatus("idle", "idle", "waiting");
appendLog("Ready. Pick a room and connect.");

connectButton.addEventListener("click", () => {
  connect().catch((error) => {
    appendLog(`Connect failed: ${error.message}`);
    setStatus("error", "idle", state.peerId ? `peer ${state.peerId}` : "waiting");
    disconnect("connect failed", true);
  });
});

disconnectButton.addEventListener("click", () => {
  disconnect("manual disconnect");
});

copyLinkButton.addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(roomUrl());
    appendLog("Room link copied.");
  } catch {
    appendLog("Could not copy link automatically.");
  }
});

clearLogButton.addEventListener("click", () => {
  logElement.textContent = "";
});

roomInput.addEventListener("input", () => {
  updateShareLink();
});

sourceSelect.addEventListener("change", () => {
  updateShareLink();
});

window.addEventListener("beforeunload", () => {
  disconnect("page unload");
});

function setStatus(wsStatus, rtcStatus, peerStatus) {
  wsStatusLabel.textContent = wsStatus;
  rtcStatusLabel.textContent = rtcStatus;
  peerStatusLabel.textContent = peerStatus;
}

function appendLog(message) {
  const time = new Date().toLocaleTimeString();
  logElement.textContent += `[${time}] ${message}\n`;
  logElement.scrollTop = logElement.scrollHeight;
}

function defaultNickname() {
  return `guest-${randomId("").slice(-4)}`;
}

function randomId(prefix) {
  const bytes = new Uint8Array(8);
  crypto.getRandomValues(bytes);
  const suffix = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
  return prefix ? `${prefix}-${suffix}` : suffix;
}

function roomUrl() {
  const url = new URL(window.location.href);
  url.searchParams.set("room", roomInput.value.trim() || "demo");
  url.searchParams.set("source", sourceSelect.value);
  url.searchParams.delete("client");
  url.searchParams.delete("name");
  return url.toString();
}

function updateShareLink() {
  const url = roomUrl();
  shareLink.textContent = url;
  shareLink.href = url;
}

function persistSettings() {
  localStorage.setItem("video-call.room", roomInput.value.trim() || "demo");
  localStorage.setItem("video-call.nickname", nicknameInput.value.trim() || defaultNickname());
}

async function connect() {
  if (state.socket) {
    return;
  }

  persistSettings();
  state.roomId = roomInput.value.trim() || "demo";
  state.nickname = nicknameInput.value.trim() || defaultNickname();
  state.source = sourceSelect.value;
  state.clientId = randomId("client");
  clientIdLabel.textContent = state.clientId;
  state.peerId = "";
  state.initiator = false;
  state.pendingMessages = [];

  updateShareLink();

  appendLog(`Connecting to room "${state.roomId}" as ${state.nickname}.`);
  connectButton.disabled = true;

  state.localStream = await createLocalStream(state.source);
  localVideo.srcObject = state.localStream;
  await localVideo.play().catch(() => {});

  const socket = new WebSocket(wsUrl(state.roomId, state.clientId));
  state.socket = socket;

  socket.addEventListener("open", () => {
    setStatus("open", "idle", "waiting");
    appendLog("WebSocket connected.");
    flushPendingMessages();
  });
  socket.addEventListener("message", onSocketMessage);
  socket.addEventListener("close", () => {
    appendLog("WebSocket closed.");
    if (state.socket === socket) {
      disconnect("socket closed", true);
    }
  });
  socket.addEventListener("error", () => {
    appendLog("WebSocket error.");
  });

  disconnectButton.disabled = false;
}

async function createLocalStream(source) {
  if (source === "camera") {
    if (!navigator.mediaDevices?.getUserMedia) {
      appendLog("Camera API unavailable, using demo stream.");
    } else {
      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          video: true,
          audio: true,
        });
        localSourceLabel.textContent = "camera + mic";
        appendLog("Camera stream ready.");
        return stream;
      } catch (error) {
        appendLog(`Camera access failed, falling back to demo stream: ${error.message}`);
      }
    }
  }

  localSourceLabel.textContent = "demo stream";
  return createDemoStream();
}

function createDemoStream() {
  const canvas = document.createElement("canvas");
  canvas.width = 960;
  canvas.height = 540;
  const context = canvas.getContext("2d");
  const stream = canvas.captureStream(24);

  state.demoRunning = true;
  state.demoFrame = 0;
  if (state.demoAnimationId) {
    cancelAnimationFrame(state.demoAnimationId);
  }

  const render = () => {
    if (!state.demoRunning) {
      return;
    }

    state.demoFrame += 1;
    const width = canvas.width;
    const height = canvas.height;

    const gradient = context.createLinearGradient(0, 0, width, height);
    gradient.addColorStop(0, "#06111f");
    gradient.addColorStop(1, "#12304b");
    context.fillStyle = gradient;
    context.fillRect(0, 0, width, height);

    context.fillStyle = "rgba(104, 225, 253, 0.12)";
    context.fillRect(52, 52, width - 104, height - 104);

    context.fillStyle = "#e8eefb";
    context.font = "bold 44px Inter, sans-serif";
    context.fillText("Demo Stream", 72, 124);

    context.font = "24px Inter, sans-serif";
    context.fillStyle = "#9db0cf";
    context.fillText(`Room: ${state.roomId || "demo"}`, 72, 172);
    context.fillText(`Client: ${state.clientId}`, 72, 206);
    context.fillText(new Date().toLocaleTimeString(), 72, 246);

    const pulseX = width * 0.5 + Math.sin(state.demoFrame / 20) * 160;
    const pulseY = height * 0.58 + Math.cos(state.demoFrame / 18) * 48;

    context.beginPath();
    context.fillStyle = "rgba(124, 222, 156, 0.85)";
    context.arc(pulseX, pulseY, 70 + Math.sin(state.demoFrame / 14) * 16, 0, Math.PI * 2);
    context.fill();

    context.beginPath();
    context.strokeStyle = "rgba(104, 225, 253, 0.95)";
    context.lineWidth = 8;
    context.arc(width * 0.72, height * 0.34, 58 + Math.cos(state.demoFrame / 16) * 12, 0, Math.PI * 2);
    context.stroke();

    context.fillStyle = "rgba(8, 17, 31, 0.72)";
    context.fillRect(52, height - 118, width - 104, 66);
    context.fillStyle = "#68e1fd";
    context.font = "22px Inter, sans-serif";
    context.fillText("You can use demo mode without camera permissions.", 72, height - 76);

    state.demoAnimationId = requestAnimationFrame(render);
  };

  state.demoAnimationId = requestAnimationFrame(render);
  return stream;
}

function wsUrl(roomId, clientId) {
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  const url = new URL(`${protocol}//${window.location.host}/ws`);
  url.searchParams.set("room", roomId);
  url.searchParams.set("client", clientId);
  return url.toString();
}

function onSocketMessage(event) {
  const message = JSON.parse(event.data);
  handleSignal(message).catch((error) => appendLog(`Signal error: ${error.message}`));
}

async function handleSignal(message) {
  switch (message.type) {
    case "join":
      await handleJoin(message.payload || {});
      break;
    case "offer":
      await handleOffer(message.payload || {});
      break;
    case "answer":
      await handleAnswer(message.payload || {});
      break;
    case "ice_candidate":
      await handleIceCandidate(message.payload || null);
      break;
    case "leave":
      handleLeave(message.payload || {});
      break;
    default:
      appendLog(`Unknown signal type: ${message.type}`);
  }
}

async function handleJoin(payload) {
  if (!payload.peerId) {
    appendLog(`Joined room ${payload.roomId}, waiting for peer.`);
    setStatus("open", "idle", "waiting");
    return;
  }

  if (state.peerId && state.peerId !== payload.peerId) {
    closePeerConnection();
  }

  state.peerId = payload.peerId;
  state.initiator = state.clientId.localeCompare(payload.peerId) < 0;
  appendLog(`Peer ${payload.peerId} joined room ${payload.roomId}. ${state.initiator ? "We will create the offer." : "Waiting for their offer."}`);
  setStatus("open", state.peerConnection ? state.peerConnection.connectionState : "idle", `peer ${payload.peerId}`);

  if (state.initiator) {
    await ensurePeerConnection();
    await startOffer();
  }
}

async function handleOffer(payload) {
  state.peerId = payload?.clientId || state.peerId;
  await ensurePeerConnection();

  appendLog("Received offer.");
  await state.peerConnection.setRemoteDescription(payload);
  const answer = await state.peerConnection.createAnswer();
  await state.peerConnection.setLocalDescription(answer);
  sendSignal("answer", state.peerConnection.localDescription.toJSON());
}

async function handleAnswer(payload) {
  await ensurePeerConnection();
  appendLog("Received answer.");
  await state.peerConnection.setRemoteDescription(payload);
}

async function handleIceCandidate(payload) {
  if (!payload) {
    return;
  }

  await ensurePeerConnection();
  try {
    await state.peerConnection.addIceCandidate(payload);
    appendLog("ICE candidate added.");
  } catch (error) {
    appendLog(`Could not add ICE candidate: ${error.message}`);
  }
}

function handleLeave(payload) {
  appendLog(`Peer ${payload.clientId || "unknown"} left the room.`);
  state.peerId = "";
  closePeerConnection();
  setStatus(socketState(), "idle", "waiting");
}

async function ensurePeerConnection() {
  if (state.peerConnection) {
    return state.peerConnection;
  }

  const peerConnection = new RTCPeerConnection({
    iceServers: [],
  });

  state.peerConnection = peerConnection;
  state.remoteStream = new MediaStream();
  remoteVideo.srcObject = state.remoteStream;

  if (state.localStream) {
    state.localStream.getTracks().forEach((track) => {
      peerConnection.addTrack(track, state.localStream);
    });
  }

  peerConnection.ontrack = (event) => {
    event.streams[0]?.getTracks().forEach((track) => {
      if (!state.remoteStream.getTracks().some((existing) => existing.id === track.id)) {
        state.remoteStream.addTrack(track);
      }
    });
    remoteVideo.play().catch(() => {});
  };

  peerConnection.onicecandidate = (event) => {
    if (event.candidate) {
      sendSignal("ice_candidate", event.candidate.toJSON());
    }
  };

  peerConnection.onconnectionstatechange = () => {
    rtcStatusLabel.textContent = peerConnection.connectionState;
    appendLog(`RTC state: ${peerConnection.connectionState}`);
  };

  peerConnection.oniceconnectionstatechange = () => {
    appendLog(`ICE state: ${peerConnection.iceConnectionState}`);
  };

  return peerConnection;
}

async function startOffer() {
  if (!state.peerConnection) {
    return;
  }

  const offer = await state.peerConnection.createOffer();
  await state.peerConnection.setLocalDescription(offer);
  sendSignal("offer", state.peerConnection.localDescription.toJSON());
  appendLog("Offer sent.");
}

function sendSignal(type, payload) {
  const message = JSON.stringify({
    type,
    payload,
  });

  if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
    state.pendingMessages.push(message);
    return;
  }

  state.socket.send(message);
}

function flushPendingMessages() {
  while (state.pendingMessages.length && state.socket?.readyState === WebSocket.OPEN) {
    state.socket.send(state.pendingMessages.shift());
  }
}

function socketState() {
  if (!state.socket) {
    return "idle";
  }

  switch (state.socket.readyState) {
    case WebSocket.CONNECTING:
      return "connecting";
    case WebSocket.OPEN:
      return "open";
    case WebSocket.CLOSING:
      return "closing";
    default:
      return "closed";
  }
}

function closePeerConnection() {
  if (state.peerConnection) {
    state.peerConnection.ontrack = null;
    state.peerConnection.onicecandidate = null;
    state.peerConnection.onconnectionstatechange = null;
    state.peerConnection.oniceconnectionstatechange = null;
    state.peerConnection.close();
  }

  state.peerConnection = null;
  state.remoteStream = new MediaStream();
  remoteVideo.srcObject = state.remoteStream;
  rtcStatusLabel.textContent = "idle";
}

function stopStream(stream) {
  stream?.getTracks().forEach((track) => track.stop());
}

function disconnect(reason, fromSocket = false) {
  if (reason) {
    appendLog(`Disconnecting: ${reason}.`);
  }

  const socket = state.socket;

  if (socket && socket.readyState === WebSocket.OPEN && !fromSocket) {
    socket.send(
      JSON.stringify({
        type: "leave",
        payload: {
          roomId: state.roomId,
          clientId: state.clientId,
        },
      }),
    );
  }

  state.socket = null;

  if (socket) {
    socket.removeEventListener("message", onSocketMessage);
    socket.close();
  }

  state.pendingMessages = [];
  state.demoRunning = false;
  if (state.demoAnimationId) {
    cancelAnimationFrame(state.demoAnimationId);
    state.demoAnimationId = 0;
  }
  closePeerConnection();
  stopStream(state.localStream);
  state.localStream = null;
  localVideo.srcObject = null;
  disconnectButton.disabled = true;
  connectButton.disabled = false;
  setStatus("idle", "idle", "waiting");
}
