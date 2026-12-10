// Postage for the ship postcards (ShipPostcard.svelte): the special stamps'
// own art, so new special stamps show up there too. The local copies stand in
// until it loads, and if it doesn't.
import { get } from "./api.js";
import olive from "./assets/stamps/olive.webp";
import vanitas from "./assets/stamps/vanitas.webp";
import monet from "./assets/stamps/monet.webp";

const postage = $state({ art: [olive, vanitas, monet] });
let loading = false;

export function loadPostage() {
  if (loading) return;
  loading = true;
  get("/box-types")
    .then((types) => {
      const art = [
        ...new Set(
          types
            .flatMap((t) => t.odds.map((o) => o.special_stamp_type.image_url))
            .filter(Boolean),
        ),
      ];
      if (art.length) postage.art = art;
    })
    .catch(() => {
      loading = false; // keep the local copies; try again next time
    });
}

// A stamp per ship, picked by its id so it's the same between visits.
export const stampFor = (id) =>
  postage.art[(Math.imul(id, 2654435761) >>> 0) % postage.art.length];
