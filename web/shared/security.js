const back = document.getElementById("back");
if (back) {
  back.addEventListener("click", (event) => {
    event.preventDefault();
    if (history.length > 1) history.back();
    else window.close();
  });
}