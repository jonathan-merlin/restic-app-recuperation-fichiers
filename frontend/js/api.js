// Seul endroit qui parle à la partie Go.
import { Call, Events } from '/wails/runtime.js';

export const api = new Proxy({}, {
  get: (_, methode) => (...args) => Call.ByName(`restaurateur-restic/internal/app.Service.${methode}`, ...args),
});

export const ecouter = (nom, suite) => Events.On(nom, (e) => suite(e.data));

// Attend si besoin la lecture complète pour connaître le poids exact.
export async function peser(chemins) {
  const p = await api.Weigh(chemins);
  if (p.connu) return p;
  await api.LoadIndex(chemins);
  return api.Weigh(chemins);
}
