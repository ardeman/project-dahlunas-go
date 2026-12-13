(function () {
  var input = document.getElementById("queue-filter");
  if (input) {
    var rows = Array.prototype.slice.call(document.querySelectorAll("[data-q]"));
    var empty = document.getElementById("queue-empty");
    input.addEventListener("input", function () {
      var q = input.value.trim().toLowerCase();
      var shown = 0;
      rows.forEach(function (row) {
        var hit = q === "" || row.getAttribute("data-q").toLowerCase().indexOf(q) !== -1;
        var item = row.closest("li") || row;
        item.hidden = !hit;
        if (hit) shown++;
      });
      document.querySelectorAll("[data-queue]").forEach(function (section) {
        var had = section.querySelector("[data-q]");
        var visible = section.querySelectorAll("li:not([hidden]) [data-q]").length;
        var total = section.querySelector("[data-total]");
        if (total) total.textContent = q === "" ? total.getAttribute("data-total") : String(visible);
        section.hidden = q !== "" && !!had && visible === 0;
      });
      if (empty) empty.hidden = q === "" || shown > 0;
    });
  }

  document.addEventListener("click", function (event) {
    var button = event.target.closest("[data-copy]");
    if (!button) return;
    var text = button.getAttribute("data-copy") || "";
    var idle = button.getAttribute("data-label") || button.textContent;
    button.setAttribute("data-label", idle);
    copyText(text).then(function () {
      button.classList.add("on");
      button.textContent = button.getAttribute("data-copied") || idle;
      window.setTimeout(function () {
        button.classList.remove("on");
        button.textContent = idle;
      }, 1400);
    }, function () {
      button.textContent = button.getAttribute("data-failed") || idle;
    });
  });

  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      return navigator.clipboard.writeText(text);
    }
    return new Promise(function (resolve, reject) {
      var area = document.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.style.position = "fixed";
      area.style.left = "-9999px";
      document.body.appendChild(area);
      area.select();
      try {
        document.execCommand("copy") ? resolve() : reject(new Error("copy"));
      } catch (err) {
        reject(err);
      }
      area.remove();
    });
  }
})();
