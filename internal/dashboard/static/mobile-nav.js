"use strict";

(() => {
  const navigation = document.getElementById("mobile-navigation");
  if (!navigation || typeof window.matchMedia !== "function") return;

  const mobile = window.matchMedia("(max-width: 760px)");
  const syncDisclosure = () => {
    navigation.open = !mobile.matches;
  };

  syncDisclosure();
  if (typeof mobile.addEventListener === "function") {
    mobile.addEventListener("change", syncDisclosure);
  } else if (typeof mobile.addListener === "function") {
    mobile.addListener(syncDisclosure);
  }

  for (const link of navigation.querySelectorAll("nav a")) {
    link.addEventListener("click", () => {
      if (mobile.matches) navigation.open = false;
    });
  }
})();
