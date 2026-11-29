# AnyChart

AnyChart is a JavaScript charting library. Four products share one API:

- [AnyChart](https://www.anychart.com/products/anychart/overview/): interactive charts designed to be embedded and integrated into web, desktop and mobile apps.
- [AnyStock](https://www.anychart.com/products/anystock/overview/): stock charts to visualize and analyze financial or any timeline-based data.
- [AnyMap](https://www.anychart.com/products/anymap/overview/): interactive map charts with drilldown and routes.
- [AnyGantt](https://www.anychart.com/products/anygantt/overview/): Gantt, resource and PERT charts.

All of them are in `js/anychart-bundle.min.js` in this folder.

`index.html` in this folder is a start page built from these files: one live example per product, with its code. Open it from disk.

## Use the files

Reference the stylesheet and the bundle from your page, then create a chart:

```html
<link rel="stylesheet" href="css/anychart-ui.min.css">
<script src="js/anychart-bundle.min.js"></script>
```

```html
<div id="container" style="width: 600px; height: 400px;"></div>
<script>
  var chart = anychart.column([['Mon', 5], ['Tue', 8], ['Wed', 3], ['Thu', 6]]);
  chart.container('container');
  chart.draw();
</script>
```

To load less, use `js/anychart-base.min.js` or `js/anychart-core.min.js` with one module from `js/` per chart type; themes, locales and maps load the same way from `js/`, `locales/` and `geodata/`. Which file holds what: https://docs.anychart.com/Quick_Start/Modules

## Where to go next

- Documentation: https://docs.anychart.com/ (guides and samples for every chart type)
- API reference: https://api.anychart.com/ (every method and setting)
- Playground: https://playground.anychart.com/ (edit and run samples in the browser)
- Support: https://support.anychart.com/ (questions to the AnyChart team)
- Chartopedia: https://www.anychart.com/chartopedia/usage-type/ (which chart fits your data)
- Buy a license: https://www.anychart.com/buy/ , or get a free non-commercial license: https://www.anychart.com/buy/non-commercial-license/

## License

Without a license key, each chart shows a trial label in a corner. The trial has every feature and is for evaluation; license types and what each one covers are on https://www.anychart.com/buy/ .

You get the key in your customer area after you buy a license. Apply it before you create a chart; with a key you can hide the label:

```js
anychart.licenseKey("YOUR-LICENSE-KEY");
// ...create the chart, then:
chart.credits().enabled(false);
```

Label settings and the key: https://docs.anychart.com/Quick_Start/Credits . For support, go to https://support.anychart.com/
